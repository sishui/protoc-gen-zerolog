package main

import (
	"math"
	"time"

	"github.com/rs/zerolog/log"
	"google.golang.org/genproto/googleapis/type/latlng"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/sishui/protoc-gen-zerolog/example/gen"
)

func main() {
	bar := &gen.Types{
		SecretVal:    "",
		DoubleVal:    1.0,
		FloatVal:     1.0,
		Int32Val:     123,
		Int64Val:     math.MaxInt64,
		Uint32Val:    math.MaxUint32,
		Uint64Val:    math.MaxUint64,
		Sint32Val:    math.MaxInt32,
		Sint64Val:    math.MaxInt64,
		Fixed32Val:   math.MaxUint32,
		Fixed64Val:   math.MaxUint64,
		Sfixed32Val:  math.MaxInt32,
		Sfixed64Val:  math.MaxInt64,
		BoolVal:      true,
		StringVal:    "this is a string",
		BytesVal:     []byte("this is a byte array"),
		EnumVal:      gen.Types_ENUM_2,
		OtherTypeVal: &gen.OtherType1{OtherStringVal: "OtherTypeVal string", OtherSecretVal: &fieldmaskpb.FieldMask{Paths: []string{"foo", "bar"}}},
		NestedTypeVal: &gen.Types_NestedType{
			NestedStringVal: "NestedTypeVal string",
			NestedSecretVal: &fieldmaskpb.FieldMask{Paths: []string{"foo", "bar"}},
		},
		OtherTypeNestedTypeVal: &gen.OtherType2_NestedType{
			NestedStringVal: "OtherTypeNestedTypeVal string",
			NestedSecretVal: &fieldmaskpb.FieldMask{Paths: []string{"foo", "bar"}},
		},
		OneofVal:                  &gen.Types_OneofStringVal{OneofStringVal: "OneofStringVal string"},
		MapVal1:                   map[string]string{"key1": "value1"},
		MapVal2:                   map[string]*gen.OtherType1{"key2": {OtherStringVal: "OtherType1 string"}},
		MapEmptyVal:               map[string]string{},
		RepeatedVal1:              []string{"val1", "val2"},
		RepeatedVal2:              []gen.Types_Enum{gen.Types_ENUM_2, gen.Types_ENUM_1},
		RepeatedVal3:              []*gen.OtherType1{{OtherStringVal: "OtherType1 string1"}, {OtherStringVal: "OtherType1 string2"}},
		RepeatedEmptyVal:          []string{},
		XString:                   "xstring",
		OptionalVal:               ptr("OptionalVal string"),
		OptionalNotPresentVal:     ptr("OptionalNotPresentVal string"),
		OptionalEnum:              ptr(gen.Types_ENUM_2),
		OptionalNotPresentEnum:    ptr(gen.Types_ENUM_1),
		OptionalMessage:           &gen.OtherType3{Val: "OptionalMessage string"},
		OptionalNotPresentMessage: &gen.OtherType3{Val: "OptionalNotPresentMessage string"},
		PresentMessage:            &gen.OtherType3{Val: "PresentMessage string"},
		NotPresentMessage:         &gen.OtherType3{Val: "NotPresentMessage string"},
	}
	log.Info().Object("bar", bar).Send()
	foo := &gen.TestMessages{
		Timestamp:               timestamppb.New(time.Now()),
		Duration:                durationpb.New(time.Duration(1000000000)),
		Location:                &latlng.LatLng{Latitude: 0, Longitude: 0},
		NestedSecretVal:         &fieldmaskpb.FieldMask{Paths: []string{"foo", "bar"}},
		RepeatedNestedSecretVal: []*fieldmaskpb.FieldMask{{Paths: []string{"foo", "bar"}}, {Paths: []string{"baz", "qux"}}},
		RepeatedLocation:        []*latlng.LatLng{{Latitude: 0, Longitude: 0}, {Latitude: 1, Longitude: 1}},
	}

	mm := &gen.TestMap{
		Int32UserMap: map[int32]*gen.User{
			1: {
				Int32Map: map[int32]string{1: "1"},
			},
			2: {
				BoolMap: map[bool]string{true: "true"},
			},
		},
	}
	user := &gen.User{
		FriendMap: map[int32]*gen.Friend{
			1: {
				Name:    "friend1",
				Age:     20,
				Address: map[int32]string{1: "Beijing", 2: "New York"},
				Others: map[uint32]*gen.Others{
					1: {
						StringMap: map[bool]int32{true: 1},
					},
				},
			},
		},
	}
	dump(user)
	dump(bar)
	dump(foo)
	dump(mm)
}

func ptr[T any](v T) *T {
	return &v
}

func dump(message proto.Message) {
	log.Info().Interface("message", message).Send()
}
