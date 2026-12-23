package interceptor

import (
	"context"
	"errors"
	"log/slog"
	"time"

	connect "connectrpc.com/connect/v2"
	"micro-ledger/ent"
)

// NewLoggingAndErrorInterceptor 记录每次 Connect v2 RPC 的耗时与结果，
// 并将 Ent 错误统一翻译为结构化 Connect 错误码。
func NewLoggingAndErrorInterceptor() connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			start := time.Now()
			err := next(ctx, spec, stream)
			duration := time.Since(start)

			if err != nil {
				mappedErr := mapEntError(err)
				slog.Error("rpc failed",
					"procedure", spec.Procedure,
					"code", connect.CodeOf(mappedErr).String(),
					"duration", duration,
					"err", err,
				)
				return mappedErr
			}

			slog.Info("rpc ok",
				"procedure", spec.Procedure,
				"duration", duration,
			)
			return nil
		}
	}
}

func mapEntError(err error) error {
	var connectErr *connect.Error
	if errors.As(err, &connectErr) {
		return err
	}
	switch {
	case ent.IsNotFound(err):
		return connect.NewError(connect.CodeNotFound, err.Error())
	case ent.IsConstraintError(err):
		return connect.NewError(connect.CodeAlreadyExists, err.Error())
	case ent.IsValidationError(err):
		return connect.NewError(connect.CodeInvalidArgument, err.Error())
	default:
		return connect.NewError(connect.CodeInternal, "internal server error")
	}
}
