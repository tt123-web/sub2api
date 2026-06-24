package service

import "context"

// upstreamCustomHeadersContextKey 用于在 context 中携带「账号级」上游自定义请求头。
// 与 http_upstream_profile.go 中的 profile 一样，在各协议 forward 入口注入，
// 最终由 repository 层的 http_upstream 在发起请求前统一应用到 *http.Request。
type upstreamCustomHeadersContextKey struct{}

// WithUpstreamCustomHeaders 把账号级自定义请求头注入 ctx。
// headers 为空时不修改 ctx（避免覆盖已有值 / 多余分配）。
func WithUpstreamCustomHeaders(ctx context.Context, headers map[string]string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(headers) == 0 {
		return ctx
	}
	return context.WithValue(ctx, upstreamCustomHeadersContextKey{}, headers)
}

// UpstreamCustomHeadersFromContext 取出账号级自定义请求头，未设置时返回 nil。
func UpstreamCustomHeadersFromContext(ctx context.Context) map[string]string {
	if ctx == nil {
		return nil
	}
	headers, ok := ctx.Value(upstreamCustomHeadersContextKey{}).(map[string]string)
	if !ok {
		return nil
	}
	return headers
}
