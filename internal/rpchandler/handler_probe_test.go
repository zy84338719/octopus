package rpchandler_test

import (
	"context"
	"testing"

	"github.com/zy84338719/octopus/internal/rpchandler"
	octopusrpc "github.com/zy84338719/octopus/kitex_gen/octopusrpc"
)

func TestHandlerDirectTrigger(t *testing.T) {
	setupRPCFixture(t)
	resp, err := rpchandler.New().TriggerTaskByToken(context.Background(), &octopusrpc.TriggerTaskReq{TriggerToken: "direct-bogus"})
	t.Logf("DIRECT handler resp=%+v err=%v isNil=%v", resp, err, err == nil)
	if err == nil {
		t.Fatal("direct call should error")
	}
}
