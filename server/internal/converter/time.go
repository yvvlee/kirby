package converter

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
)

// timestamp converts a database timestamp while leaving zero values absent.
func timestamp(value time.Time) *timestamppb.Timestamp {
	if value.IsZero() {
		return nil
	}
	return timestamppb.New(value)
}

func optionalTime(value *time.Time) *timestamppb.Timestamp {
	if value == nil {
		return nil
	}
	return timestamp(*value)
}
