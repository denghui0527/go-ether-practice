package main

import (
	"context"
	"crypto/ecdsa"
	"flag"
	"fmt"
	"log"
	"math/big"
	"os"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

/*
使用Sepolia测试网络实现基础的区块链交互，包括查询区块和发送交易。具体任务

环境搭建
安装必要的开发工具，如Go语言环境、go-ethereum库。
注册Infura账户，获取Sepolia测试网络的API Key。
查询块
编写Go代码，使用ethclient连接到Sepolia测试网络。
实现查询指定区块号的区块信息，包括区块的哈希、时间、交易数量等。
输出结果查询到控制台。
发送交易
准备一个Sepolia测试网络的以太坊账户，并获取其私钥。
编写Go代码，使用ethclient连接到Sepolia测试网络。
构造简单的以太币转账交易，指定发送方、接收方和转账金额。
对交易进行签名，将签名后的交易发送到网络。
输出交易的哈希值。
*/
func main() {
	blockNumber := flag.String("number", "", "The block number to be queried")
	mode := flag.Bool("send", false, "Send the transaction")
	to := flag.String("to", "", "The recipient address")
	amountEth := flag.Float64("amount", 0, "The value to transfer in wei")
	flag.Parse()
	rpcUrl := os.Getenv("ETH_RPC_URL")
	if rpcUrl == "" {
		log.Fatalln("ETH_RPC_URL environment variable not set")
	}
	privateKey := os.Getenv("PRIVATE_KEY")
	if privateKey == "" {
		log.Fatalln("PRIVATE_KEY environment variable not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	ethclient, err := ethclient.DialContext(ctx, rpcUrl)
	if err != nil {
		log.Fatalln("ethclient.DialContext:", err)
	}
	if *mode == false {
		// 查询区块
		queryBlockInfo(ctx, ethclient, *blockNumber)
	} else {
		// 发送交易
		// 发送交易模式
		if *to == "" || *amountEth <= 0 {
			log.Fatal("send mode requires --to and --amount flags")
		}
		sendTransaction(ctx, ethclient, privateKey, *to, *amountEth)
	}

}

func sendTransaction(ctx context.Context, client *ethclient.Client, privatekey string, to string, amountEth float64) {
	//类型转换
	toAddress := common.HexToAddress(to)
	// 转换 ETH 金额为 Wei
	// amountEth * 1e18
	amountWei := new(big.Float).Mul(
		big.NewFloat(amountEth),
		big.NewFloat(1e18),
	)
	valueWei, _ := amountWei.Int(nil)

	//私钥获取账户
	priKey, err := crypto.HexToECDSA(trim0x(privatekey))
	if err != nil {
		log.Fatalf("私钥转换失败: %v", err)
	}
	publicKey := priKey.Public()
	publicKeyECDSA, ok := publicKey.(*ecdsa.PublicKey)
	if !ok {
		log.Fatal("error casting public key to ECDSA")
	}
	fromAddress := crypto.PubkeyToAddress(*publicKeyECDSA)

	// 获取链 ID
	chainID, err := client.ChainID(ctx)
	if err != nil {
		log.Fatalf("failed to get chain id: %v", err)
	}

	// 获取 nonce
	nonce, err := client.PendingNonceAt(ctx, fromAddress)
	if err != nil {
		log.Fatalf("failed to get nonce: %v", err)
	}

	// 获取的 Gas小费 价格（使用 EIP-1559 动态费用）
	gasTipCap, err := client.SuggestGasTipCap(ctx)
	if err != nil {
		log.Fatalf("failed to get gas tip cap: %v", err)
	}

	// 获取 base fee，计算 fee cap
	header, err := client.HeaderByNumber(ctx, nil)
	if err != nil {
		log.Fatalf("failed to get header: %v", err)
	}

	baseFee := header.BaseFee
	if baseFee == nil {
		// 如果不支持 EIP-1559，使用传统 gas price
		gasPrice, err := client.SuggestGasPrice(ctx)
		if err != nil {
			log.Fatalf("failed to get gas price: %v", err)
		}
		baseFee = gasPrice
	}

	// fee cap = base fee * 2 + tip cap（简单策略）
	gasFeeCap := new(big.Int).Add(
		new(big.Int).Mul(baseFee, big.NewInt(2)),
		gasTipCap,
	)

	// 估算 Gas Limit（普通转账固定为 21000）
	gasLimit := uint64(21000)

	// 计算总费用：value + gasFeeCap * gasLimit
	totalCost := new(big.Int).Add(
		valueWei,
		new(big.Int).Mul(gasFeeCap, big.NewInt(int64(gasLimit))),
	)
	// 检查余额是否足够
	balance, err := client.BalanceAt(ctx, fromAddress, nil)
	if err != nil {
		log.Fatalf("failed to get balance: %v", err)
	}

	if balance.Cmp(totalCost) < 0 {
		log.Fatalf("insufficient balance: have %s wei, need %s wei", balance.String(), totalCost.String())
	}

	// 构造交易（EIP-1559 动态费用交易）
	txData := &types.DynamicFeeTx{
		ChainID:   chainID,
		Nonce:     nonce,
		GasTipCap: gasTipCap,
		GasFeeCap: gasFeeCap,
		Gas:       gasLimit,
		To:        &toAddress,
		Value:     valueWei,
		Data:      nil,
	}
	tx := types.NewTx(txData)

	// 签名交易
	signer := types.NewLondonSigner(chainID)
	signedTx, err := types.SignTx(tx, signer, priKey)
	if err != nil {
		log.Fatalf("failed to sign transaction: %v", err)
	}

	// 发送交易
	if err := client.SendTransaction(ctx, signedTx); err != nil {
		log.Fatalf("failed to send transaction: %v", err)
	}

	// 输出交易信息
	fmt.Println("=== Transaction Sent ===")
	fmt.Printf("From       : %s\n", fromAddress.Hex())
	fmt.Printf("To         : %s\n", toAddress.Hex())
	fmt.Printf("Value      : %s ETH (%s Wei)\n", fmt.Sprintf("%.6f", amountEth), valueWei.String())
	fmt.Printf("Gas Limit  : %d\n", gasLimit)
	fmt.Printf("Gas Tip Cap: %s Wei\n", gasTipCap.String())
	fmt.Printf("Gas Fee Cap: %s Wei\n", gasFeeCap.String())
	fmt.Printf("Nonce      : %d\n", nonce)
	fmt.Printf("Tx Hash    : %s\n", signedTx.Hash().Hex())
	fmt.Println("\nTransaction is pending. Use --tx flag to query status:")
	fmt.Printf("  go run main.go --tx %s\n", signedTx.Hash().Hex())

}

func queryBlockInfo(ctx context.Context, client *ethclient.Client, number string) {
	//实现查询指定区块号的区块信息，包括区块的哈希、时间、交易数量等。
	var blcok *types.Block
	var err error
	if number == "" {
		blcok, err = client.BlockByNumber(ctx, nil)
		if err != nil {
			log.Fatalf("查询最新区块失败: %v", err)
		}
		fmt.Println("=== 最新区块信息 ===")
	} else {
		// 如果number不为空，将字符串转为 *big.Int
		blockNum, ok := new(big.Int).SetString(number, 10)
		if !ok {
			log.Fatalf("区块号格式错误: %s，请输入有效的十进制数字", number)
		}
		blcok, err = client.BlockByNumber(ctx, blockNum)
		if err != nil {
			log.Fatalf("查询最新区块失败: %v", err)
		}
		fmt.Printf("=== 区块 %s 信息 ===\n", number)
	}

	//打印区块信息
	fmt.Printf("区块哈希: %s\n", blcok.Hash().Hex())
	fmt.Printf("父区块哈希: %s\n", blcok.Header().ParentHash.Hex())
	fmt.Printf("交易数量: %d\n", len(blcok.Transactions()))
	fmt.Printf("时间: %s\n", time.Unix(int64(blcok.Header().Time), 0).Format("2006-01-02 15:04:05"))
}

// trim0x 移除十六进制字符串前缀 "0x"
func trim0x(s string) string {
	if len(s) >= 2 && s[:2] == "0x" {
		return s[2:]
	}
	return s
}
