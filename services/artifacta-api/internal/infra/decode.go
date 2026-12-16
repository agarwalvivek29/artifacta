package infra

import (
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// decode reads a stored record. It ignores unknown fields, so this version can
// run on data written by a newer one (ADR-0032). 0.3.0 and earlier do not, which
// is why existing messages must not gain fields until those versions are gone.
func decode(b []byte, m proto.Message) error {
	return protojson.UnmarshalOptions{DiscardUnknown: true}.Unmarshal(b, m)
}
