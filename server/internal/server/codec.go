package server

import (
	"github.com/go-kratos/kratos/v3/encoding"
	kratosprotojson "github.com/go-kratos/kratos/v3/encoding/protojson"
	"google.golang.org/protobuf/encoding/protojson"
)

// jsonCodec exposes protobuf JSON through the public application/json media type.
// Encoding and decoding remain delegated to Kratos's protojson implementation.
type jsonCodec struct {
	encoding.Codec
}

// Name preserves the HTTP media type expected by JSON clients.
// Parameters: none.
// Returns: the application/json codec subtype.
// Throws: none.
func (jsonCodec) Name() string {
	return "json"
}

func init() {
	// Configure and register the shared codec before any HTTP server starts.
	kratosprotojson.MarshalOptions = protojson.MarshalOptions{
		UseProtoNames:   true,
		EmitUnpopulated: true,
	}
	kratosprotojson.UnmarshalOptions = protojson.UnmarshalOptions{
		DiscardUnknown: true,
	}
	encoding.RegisterCodec(jsonCodec{
		Codec: encoding.GetCodec(kratosprotojson.Name),
	})
}
