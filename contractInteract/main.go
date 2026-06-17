package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"math/big"
	"os"
	"time"

	"github.com/denghui0527/go-ether-practice/contractInteract/binding"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

func main() {
	contractAddress := flag.String("contractAddress", "", "The contract address")
	flag.Parse()
	if *contractAddress == "" {
		log.Fatal("contractAddress flag is required")
	}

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

	// 转换为 common.Address 类型
	contractAddr := common.HexToAddress(*contractAddress)
	contract, err := binding.NewMyERC20(contractAddr, ethclient)
	if err != nil {
		log.Fatalln("NewMyERC20:", err)
	}

	// 4. 查询合约名称（只读调用）
	name, err := contract.Name(nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("合约名称: %s\n", name)

	priKey, err := crypto.HexToECDSA(trim0x(privateKey))
	if err != nil {
		log.Fatal(err)
	}
	// 5. 构造交易选项（用于写入调用）
	auth, err := bind.NewKeyedTransactorWithChainID(priKey, big.NewInt(31337)) // Sepolia chain ID
	if err != nil {
		log.Fatal(err)
	}

	// 6. 调用 mint 方法（写入调用）
	toAddress := common.HexToAddress("0x70997970C51812dc3A010C7d01b50e0d17dc79C8")
	amount := big.NewInt(1000000000000000000) // 1 个代币（18 位小数）
	//tx, err := contract.Mint(auth, toAddress, amount)
	//if err != nil {
	//	log.Fatal(err)
	//}
	//fmt.Printf("交易已发送，哈希: %s\n", tx.Hash().Hex())

	// 7. 查询余额（只读调用）
	balance, err := contract.BalanceOf(nil, toAddress)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("余额: %s\n", balance.String())

	// 8. 调用 transfer 方法（写入调用）
	tx, err := contract.Transfer(auth, toAddress, amount)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("交易已发送，哈希: %s\n", tx.Hash().Hex())

	// 9. 查询余额（只读调用）
	balance2, err := contract.BalanceOf(nil, toAddress)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("余额: %s\n", balance2.String())

	//10.查询交易事件
	// 过滤 Transfer 事件
	iter, err := contract.FilterTransfer(nil, nil, nil) // 参数可过滤地址
	if err != nil {
		// 处理错误
	}
	for iter.Next() {
		event := iter.Event
		fmt.Printf("From: %s, To: %s, Value: %s\n",
			event.From.Hex(), event.To.Hex(), event.Value.String())
	}

}

// trim0x 移除十六进制字符串前缀 "0x"
func trim0x(s string) string {
	if len(s) >= 2 && s[:2] == "0x" {
		return s[2:]
	}
	return s
}
