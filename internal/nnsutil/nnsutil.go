package nnsutil

import (
	"context"
	"sync"
	"time"

	"github.com/oekit/nns"
	"github.com/oekit/nns-endpoint"
)

// NNSClient is the NNS client instance, set by main.go during init.
var NNSClient *nns.NNSClient

// 端点工厂进程级惰性单例（oekit 起工厂生命周期由调用方管理）：
// NNSClient 不再直接暴露 MakeHTTPEndpoint，端点创建收敛进工厂，
// 由其统一管理 HTTP 客户端与按服务熔断器
var (
	epFactoryOnce sync.Once
	epFactory     *endpoint.HTTPEndpointFactory
)

func httpEndpointFactory() *endpoint.HTTPEndpointFactory {
	epFactoryOnce.Do(func() {
		if NNSClient != nil {
			epFactory = endpoint.NewHTTPEndpointFactory(NNSClient.ServiceClient())
		}
	})
	return epFactory
}

// CallOption 调用选项。
type CallOption struct {
	headers map[string]string
	query   map[string]string
	timeout time.Duration
}

// WithQuery 设置查询参数。
func WithQuery(key, value string) CallOption {
	return CallOption{query: map[string]string{key: value}}
}

// mergeCallOptions 合并多个选项。
func mergeCallOptions(opts ...CallOption) CallOption {
	result := CallOption{}
	for _, o := range opts {
		for k, v := range o.headers {
			if result.headers == nil {
				result.headers = make(map[string]string)
			}
			result.headers[k] = v
		}
		for k, v := range o.query {
			if result.query == nil {
				result.query = make(map[string]string)
			}
			result.query[k] = v
		}
		if o.timeout > 0 {
			result.timeout = o.timeout
		}
	}
	return result
}

// CallHTTP 通过 NNS 调用远程 HTTP 服务。
func CallHTTP(ctx context.Context, serviceName, method, path string, body any, result any, opts ...CallOption) error {
	if NNSClient == nil {
		return nil
	}

	factory := httpEndpointFactory()
	if factory == nil {
		return nil
	}
	ep, err := factory.MakeEndpoint(serviceName)
	if err != nil {
		return err
	}

	o := mergeCallOptions(opts...)

	req := endpoint.HTTPRequest{
		Method:  method,
		Path:    path,
		Body:    body,
		Header:  o.headers,
		Query:   o.query,
		Result:  result,
		Timeout: o.timeout,
	}

	_, err = ep(ctx, req)
	return err
}
