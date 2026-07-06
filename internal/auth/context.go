package auth

import (
	"context"
)

type contextKey string

const userContextKey contextKey = "auth_user"

func WithUser(ctx context.Context, info *UserInfo) context.Context {
	return context.WithValue(ctx, userContextKey, info)
}

func GetUser(ctx context.Context) *UserInfo {
	info, ok := ctx.Value(userContextKey).(*UserInfo)
	if !ok {
		return &UserInfo{UserID: "anonymous"}
	}
	return info
}
