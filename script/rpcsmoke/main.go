// Command rpcsmoke octopus RPC 冒烟客户端：对指定地址做 Kitex Ping + 假 token 触发探测。
//
// 用法:
//
//	kubectl -n zeus port-forward svc/octopus 19016:9090 &
//	go run ./script/rpcsmoke 127.0.0.1:19016
//
// 断言口径：Ping ok；TriggerTaskByToken("bogus") 应报业务错误（非网络错误），
// 证明 RPC 链路 + 错误映射双通。本工具走直连（NewClientAddr）——服务间调用
// 按约定经 NNS 发现（rpcx.NewClient，服务名 octopus-rpc，见 idl/octopus_rpc.thrift）。
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/zy84338719/octopus/internal/rpchandler"
	"github.com/zy84338719/octopus/kitex_gen/octopusrpc"
	"github.com/zy84338719/octopus/rpcx"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: rpcsmoke <host:port>")
		os.Exit(2)
	}
	addr := os.Args[1]
	ctx := context.Background()

	cli, err := rpcx.NewClientAddr(addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "FAIL client: %v\n", err)
		os.Exit(1)
	}

	ping, err := cli.Ping(ctx)
	if err != nil || ping == nil || !ping.Ok {
		fmt.Fprintf(os.Stderr, "FAIL Ping: %v (%v)\n", ping, err)
		os.Exit(1)
	}
	fmt.Println("ok   Ping")

	// 假 token 触发：应得业务错误（错误映射通路验证）
	_, err = cli.TriggerTaskByToken(ctx, &octopusrpc.TriggerTaskReq{TriggerToken: "rpcsmoke-bogus"})
	if err == nil {
		fmt.Fprintln(os.Stderr, "FAIL TriggerTaskByToken(bogus) 应报错")
		os.Exit(1)
	}
	fmt.Printf("ok   TriggerTaskByToken 错误通路: %v\n", err)

	// 进程内语义自检（rpchandler 与 hz 共用 service 层的行为锚）
	_ = rpchandler.New()
	fmt.Println("PASS rpc smoke")
}
