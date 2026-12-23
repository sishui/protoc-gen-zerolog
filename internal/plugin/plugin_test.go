package plugin

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	gengo "google.golang.org/protobuf/cmd/protoc-gen-go/internal_gengo"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func newTestProtogenOptions() (*Options, protogen.Options) {
	options := &Options{
		Omitzero:       false,
		DebugRedact:    true,
		SkipDeprecated: false,
	}
	flags := flag.FlagSet{}
	flags.BoolVar(&options.Omitzero, "omitzero", false, "omit zero values")
	flags.BoolVar(&options.DebugRedact, "debug_redact", true, "redact fields with debug_redact option")
	flags.BoolVar(&options.SkipDeprecated, "skip_deprecated", false, "skip deprecated fields")
	return options, protogen.Options{
		ParamFunc: flags.Set,
	}
}

func TestProtogenOptionsAndFlags(t *testing.T) {
	opts, _ := newTestProtogenOptions()
	if opts.Omitzero {
		t.Fatalf("expected Omitzero=false by default")
	}
	if !opts.DebugRedact {
		t.Fatalf("expected DebugRedact=true by default")
	}
	if opts.SkipDeprecated {
		t.Fatalf("expected SkipDeprecated=false by default")
	}

	redactedField := &descriptorpb.FieldOptions{DebugRedact: proto.Bool(true)}
	deprecatedField := &descriptorpb.FieldOptions{Deprecated: proto.Bool(true)}
	normalField := &descriptorpb.FieldOptions{}
	if !debugRedact(redactedField, opts) {
		t.Fatalf("expected field with debug_redact=true to be redacted by default")
	}
	if debugRedact(normalField, opts) || debugRedact(nil, opts) {
		t.Fatalf("expected normal/nil field not to be redacted")
	}
	if shouldSkipField(deprecatedField, opts) {
		t.Fatalf("expected deprecated field not skipped by default")
	}

	optsExplicit, pOptsExplicit := newTestProtogenOptions()
	reqExplicit := &pluginpb.CodeGeneratorRequest{
		Parameter: proto.String("paths=source_relative,Mfoo.proto=example.com/foo,omitzero=true,debug_redact=false,skip_deprecated=true"),
	}
	if _, err := pOptsExplicit.New(reqExplicit); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !optsExplicit.Omitzero || optsExplicit.DebugRedact || !optsExplicit.SkipDeprecated {
		t.Fatalf("unexpected parsed options: %+v", optsExplicit)
	}
	if debugRedact(redactedField, optsExplicit) {
		t.Fatalf("expected redaction disabled when debug_redact=false")
	}
	if !shouldSkipField(deprecatedField, optsExplicit) {
		t.Fatalf("expected deprecated field skipped when skip_deprecated=true")
	}

	for _, bad := range []string{
		"unknown_opt=true",
		"paths=source_relative,typo_flag",
		"omitzero=notabool",
		"debug_redact=123",
		"skip_deprecated=invalid",
	} {
		_, pOptsBad := newTestProtogenOptions()
		reqBad := &pluginpb.CodeGeneratorRequest{Parameter: proto.String(bad)}
		if _, err := pOptsBad.New(reqBad); err == nil {
			t.Fatalf("expected error for invalid parameter %q", bad)
		}
	}
}

func TestGetVersion(t *testing.T) {
	if got := GetVersion(); got == "" || got == "(devel)" {
		t.Fatalf("expected valid version, got %q", got)
	}
}

func TestPluginUnitEdgeCases(t *testing.T) {
	emptyFile := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("empty.proto"),
		Package: proto.String("empty"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("example.com/empty;empty"),
		},
	}
	enumOnlyFile := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("enum_only.proto"),
		Package: proto.String("enumonly"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("example.com/enumonly;enumonly"),
		},
		EnumType: []*descriptorpb.EnumDescriptorProto{
			{
				Name: proto.String("Color"),
				Value: []*descriptorpb.EnumValueDescriptorProto{
					{Name: proto.String("COLOR_UNSPECIFIED"), Number: proto.Int32(0)},
					{Name: proto.String("COLOR_RED"), Number: proto.Int32(1)},
				},
			},
		},
	}
	redactedMsgFile := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("secret.proto"),
		Package: proto.String("secret"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("example.com/secret;secret"),
		},
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name: proto.String("SecretMsg"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{
						Name:     proto.String("token"),
						Number:   proto.Int32(1),
						Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
						Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
						JsonName: proto.String("token"),
						Options:  &descriptorpb.FieldOptions{DebugRedact: proto.Bool(true)},
					},
				},
			},
		},
	}

	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"empty.proto", "enum_only.proto", "secret.proto"},
		Parameter:      proto.String("paths=source_relative"),
		ProtoFile:      []*descriptorpb.FileDescriptorProto{emptyFile, enumOnlyFile, redactedMsgFile},
		CompilerVersion: &pluginpb.Version{
			Major:  proto.Int32(31),
			Minor:  proto.Int32(1),
			Patch:  proto.Int32(0),
			Suffix: proto.String("rc1"),
		},
	}

	gen, err := protogen.Options{}.New(req)
	if err != nil {
		t.Fatalf("protogen.New failed: %v", err)
	}
	if err := Run(nil)(gen); err != nil {
		t.Fatalf("Run(nil) failed: %v", err)
	}

	resp := gen.Response()
	if resp.GetError() != "" {
		t.Fatalf("unexpected response error: %s", resp.GetError())
	}
	if len(resp.File) != 2 {
		t.Fatalf("expected 2 generated files (empty.proto skipped), got %d", len(resp.File))
	}

	filesByName := make(map[string]string, len(resp.File))
	for _, f := range resp.File {
		filesByName[f.GetName()] = f.GetContent()
	}

	enumContent, ok := filesByName["enum_only.pb.zerolog.go"]
	if !ok {
		t.Fatalf("expected enum_only.pb.zerolog.go to be generated")
	}
	if !strings.Contains(enumContent, "v31.1.0-rc1") {
		t.Fatalf("expected compiler version v31.1.0-rc1 in header, got:\n%s", enumContent)
	}
	if !strings.Contains(enumContent, "func (x Color) MarshalZerologObject") {
		t.Fatalf("expected Color MarshalZerologObject in enum_only.pb.zerolog.go")
	}

	secretContent, ok := filesByName["secret.pb.zerolog.go"]
	if !ok {
		t.Fatalf("expected secret.pb.zerolog.go to be generated")
	}
	if !strings.Contains(secretContent, `"[REDACTED]"`) {
		t.Fatalf("expected Run(nil) to enable DebugRedact by default, got:\n%s", secretContent)
	}
}

const latlngProtoSpec = `syntax = "proto3";
package google.type;
option go_package = "google.golang.org/genproto/googleapis/type/latlng;latlng";

message LatLng {
  double latitude = 1;
  double longitude = 2;
}
`

const proto3Spec = `syntax = "proto3";
package p3;
option go_package = "testmod/p3;p3";

import "google/protobuf/duration.proto";
import "google/protobuf/empty.proto";
import "google/protobuf/field_mask.proto";
import "google/protobuf/struct.proto";
import "google/protobuf/timestamp.proto";
import "google/protobuf/wrappers.proto";
import "google/type/latlng.proto";

enum Status {
  STATUS_UNSPECIFIED = 0;
  STATUS_ACTIVE = 1;
}

message Sub {
  string val = 1;
}

message P3Message {
  enum NestedEnum {
    NESTED_ZERO = 0;
    NESTED_TWO = 2;
  }

  string secret_scalar = 1 [debug_redact = true];
  optional string secret_opt = 2 [debug_redact = true];
  optional bytes opt_bytes = 3;
  optional bytes secret_opt_bytes = 4 [debug_redact = true];
  bool flag = 5;
  optional bool opt_flag = 6;
  string text = 7;
  bytes raw = 8;
  int32 count = 9;
  Status status = 10;
  optional Status opt_status = 11;
  Sub secret_sub = 12 [debug_redact = true];
  repeated string secret_list = 13 [debug_redact = true];
  map<string, string> secret_map = 14 [debug_redact = true];
  NestedEnum nested_enum = 15;
  repeated Sub subs = 16;
  map<string, Sub> sub_map = 17;

  oneof choice {
    string choice_str = 20;
    int64 choice_int = 21;
    bool choice_bool = 22;
    bytes choice_bytes = 23;
    string choice_secret = 24 [debug_redact = true];
    Sub choice_sub = 25;
    string choice_dep = 26 [deprecated = true];
  }

  repeated string type = 30;
  repeated string func = 31;
  repeated string x = 32;
  repeated string e = 33;
  repeated string zerolog = 34;
  repeated string strconv = 35;
  repeated string time = 36;
  map<string, string> map = 37;
  map<int32, string> range = 38;
  google.protobuf.FieldMask default = 39;
  google.protobuf.FieldMask return = 40;

  string dep_scalar = 50 [deprecated = true];
  optional string dep_opt = 51 [deprecated = true];
  repeated string dep_list = 52 [deprecated = true];
  map<string, string> dep_map = 53 [deprecated = true];
  oneof dep_only_oneof {
    string dep_only_str = 54 [deprecated = true];
  }

  google.protobuf.Timestamp ts = 60;
  repeated google.protobuf.Timestamp ts_list = 61;
  map<string, google.protobuf.Timestamp> ts_map = 62;

  google.protobuf.Duration dur = 63;
  repeated google.protobuf.Duration dur_list = 64;
  map<string, google.protobuf.Duration> dur_map = 65;

  google.protobuf.FieldMask mask = 66;
  repeated google.protobuf.FieldMask mask_list = 67;
  map<string, google.protobuf.FieldMask> mask_map = 68;

  google.protobuf.Empty empty_val = 69;
  repeated google.protobuf.Empty empty_list = 70;
  map<string, google.protobuf.Empty> empty_map = 71;

  google.protobuf.Struct st = 72;
  google.protobuf.Value dyn_val = 73;
  google.protobuf.ListValue list_val = 74;
  repeated google.protobuf.Value dyn_list = 75;
  map<string, google.protobuf.Value> dyn_map = 76;
  repeated google.protobuf.Struct st_list = 77;
  repeated google.protobuf.ListValue list_val_list = 78;

  google.protobuf.StringValue w_str = 80;
  google.protobuf.Int64Value w_i64 = 81;
  google.protobuf.UInt64Value w_u64 = 82;
  google.protobuf.Int32Value w_i32 = 83;
  google.protobuf.UInt32Value w_u32 = 84;
  google.protobuf.DoubleValue w_f64 = 85;
  google.protobuf.FloatValue w_f32 = 86;
  google.protobuf.BoolValue w_bool = 87;
  google.protobuf.BytesValue w_bytes = 88;
  repeated google.protobuf.StringValue w_str_list = 89;
  map<string, google.protobuf.Int32Value> w_i32_map = 90;
  repeated google.protobuf.Int64Value w_i64_list = 91;
  repeated google.protobuf.UInt64Value w_u64_list = 92;
  repeated google.protobuf.Int32Value w_i32_list = 93;
  repeated google.protobuf.UInt32Value w_u32_list = 94;
  repeated google.protobuf.DoubleValue w_f64_list = 95;
  repeated google.protobuf.FloatValue w_f32_list = 96;
  repeated google.protobuf.BoolValue w_bool_list = 97;
  repeated google.protobuf.BytesValue w_bytes_list = 98;

  google.type.LatLng loc = 99;
  repeated google.type.LatLng loc_list = 100;
  map<string, google.type.LatLng> loc_map = 101;

  double s_f64 = 110;
  float s_f32 = 111;
  int64 s_i64 = 112;
  uint32 s_u32 = 113;
  uint64 s_u64 = 114;
  sint32 s_si32 = 115;
  sint64 s_si64 = 116;
  fixed32 s_fx32 = 117;
  fixed64 s_fx64 = 118;
  sfixed32 s_sfx32 = 119;
  sfixed64 s_sfx64 = 120;

  optional double opt_f64 = 121;
  optional float opt_f32 = 122;
  optional int64 opt_i64 = 123;
  optional uint32 opt_u32 = 124;
  optional uint64 opt_u64 = 125;

  repeated bool rep_bool = 130;
  repeated bytes rep_bytes = 131;
  repeated double rep_f64 = 132;
  repeated float rep_f32 = 133;
  repeated Status rep_enum = 134;
  repeated uint32 rep_u32 = 135;
  repeated fixed32 rep_fx32 = 136;
  repeated uint64 rep_u64 = 137;
  repeated fixed64 rep_fx64 = 138;
  repeated int64 rep_i64 = 139;
  repeated sfixed64 rep_sfx64 = 140;

  map<bool, bool> map_bool = 150;
  map<int32, bytes> map_bytes = 151;
  map<sint32, double> map_f64 = 152;
  map<sfixed32, float> map_f32 = 153;
  map<int64, Status> map_enum = 154;
  map<sint64, uint32> map_u32 = 155;
  map<sfixed64, fixed32> map_fx32 = 156;
  map<uint32, uint64> map_u64 = 157;
  map<fixed32, fixed64> map_fx64 = 158;
  map<uint64, int32> map_i32 = 159;
  map<fixed64, int64> map_i64 = 160;
}
`

const proto2Spec = `syntax = "proto2";
package p2;
option go_package = "testmod/p2;p2";

enum Kind {
  KIND_ZERO = 0;
  KIND_ONE = 1;
}

message P2Message {
  required string req_str = 1;
  optional int32 opt_int = 2 [default = 42];
  optional bool opt_bool = 3;
  optional bytes opt_bytes = 4;
  optional Kind opt_kind = 5;
  optional string secret = 6 [debug_redact = true];
  optional group Details = 7 {
    optional string note = 8;
  }
  oneof pick {
    int32 pick_int = 9;
    string pick_secret = 10 [debug_redact = true];
    group PickGroup = 13 {
      optional string gnote = 14;
    }
  }
  repeated int32 nums = 11;
  map<int32, string> labels = 12;
  repeated group Items = 15 {
    optional string title = 16;
  }
}
`

const edition2023Spec = `edition = "2023";
package ed;
option go_package = "testmod/ed;ed";

enum Mode {
  MODE_UNKNOWN = 0;
  MODE_FAST = 1;
}

message EdChild {
  string name = 1;
}

message EdMessage {
  string explicit_str = 1;
  string implicit_str = 2 [features.field_presence = IMPLICIT];
  bool implicit_bool = 3 [features.field_presence = IMPLICIT];
  bytes explicit_bytes = 4;
  int32 explicit_int = 5;
  Mode explicit_mode = 6;
  string secret = 7 [debug_redact = true];
  EdChild delimited_child = 8 [features.message_encoding = DELIMITED];
  oneof variant {
    int32 var_int = 9;
    string var_secret = 10 [debug_redact = true];
    EdChild var_child = 11;
    EdChild var_delimited = 14 [features.message_encoding = DELIMITED];
  }
  repeated string tags = 12;
  map<string, int32> scores = 13;
  EdChild regular_child = 15;
}
`

const runtimeVerifyTestSrc = `package verify

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"google.golang.org/genproto/googleapis/type/latlng"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"testmod/edopen"
	"testmod/edopaque"
	"testmod/p2"
	"testmod/p3def"
	"testmod/p3noredact"
	"testmod/p3omit"
	"testmod/p3skipdep"
)

func marshalObj(t *testing.T, obj zerolog.LogObjectMarshaler) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	logger := zerolog.New(&buf)
	logger.Log().Object("obj", obj).Send()
	var root map[string]any
	if err := json.Unmarshal(buf.Bytes(), &root); err != nil {
		t.Fatalf("json unmarshal failed: %v\nraw: %s", err, buf.String())
	}
	m, ok := root["obj"].(map[string]any)
	if !ok {
		t.Fatalf("expected obj map, got: %#v", root)
	}
	return m
}

func TestNilMessageReceiver(t *testing.T) {
	var nilP3 *p3def.P3Message
	got := marshalObj(t, nilP3)
	if len(got) != 0 {
		t.Fatalf("expected empty object for nil receiver, got %#v", got)
	}

	var nilOpaque *edopaque.EdMessage
	gotOpaque := marshalObj(t, nilOpaque)
	if len(gotOpaque) != 0 {
		t.Fatalf("expected empty object for nil opaque receiver, got %#v", gotOpaque)
	}
}

func TestP0OptionalBytesAndRedactionDefault(t *testing.T) {
	emptyBytes := []byte{}
	nonEmptyBytes := []byte("hello")

	unsetMsg := &p3def.P3Message{
		SecretScalar: "top-secret",
	}
	gotUnset := marshalObj(t, unsetMsg)
	if gotUnset["secret_scalar"] != "[REDACTED]" {
		t.Fatalf("expected secret_scalar redacted, got %#v", gotUnset["secret_scalar"])
	}
	if _, exists := gotUnset["opt_bytes"]; exists {
		t.Fatalf("expected nil opt_bytes to be omitted, got %#v", gotUnset["opt_bytes"])
	}
	if _, exists := gotUnset["secret_opt"]; exists {
		t.Fatalf("expected unset secret_opt to be omitted, got %#v", gotUnset["secret_opt"])
	}
	if _, exists := gotUnset["choice_secret"]; exists {
		t.Fatalf("expected unselected choice_secret oneof not to be emitted, got %#v", gotUnset["choice_secret"])
	}

	setMsg := &p3def.P3Message{
		SecretScalar:   "top-secret",
		SecretOpt:      proto.String("opt-secret"),
		OptBytes:       emptyBytes,
		SecretOptBytes: nonEmptyBytes,
		SecretSub:      &p3def.Sub{Val: "sub-secret"},
		SecretList:     []string{"a"},
		SecretMap:      map[string]string{"k": "v"},
		Choice:         &p3def.P3Message_ChoiceSecret{ChoiceSecret: "oneof-secret"},
		Type:           []string{"t1"},
		Func:           []string{"f1"},
		X:              []string{"x1"},
		E:              []string{"e1"},
		Zerolog:        []string{"z1"},
		Strconv:        []string{"s1"},
		Time:           []string{"tm1"},
		Map:            map[string]string{"mk": "mv"},
		Range:          map[int32]string{7: "rv"},
		Default:        &fieldmaskpb.FieldMask{Paths: []string{"p1", "p2"}},
		Return:         &fieldmaskpb.FieldMask{Paths: []string{"r1"}},
	}
	gotSet := marshalObj(t, setMsg)
	if gotSet["opt_bytes"] != "" {
		t.Fatalf("expected empty non-nil opt_bytes='', got %#v", gotSet["opt_bytes"])
	}
	for _, key := range []string{"secret_scalar", "secret_opt", "secret_opt_bytes", "secret_sub", "secret_list", "secret_map", "choice_secret"} {
		if gotSet[key] != "[REDACTED]" {
			t.Fatalf("expected %s='[REDACTED]', got %#v", key, gotSet[key])
		}
	}

	setBytesMsg := &p3def.P3Message{
		OptBytes: nonEmptyBytes,
		Choice:   (*p3def.P3Message_ChoiceStr)(nil),
	}
	gotBytes := marshalObj(t, setBytesMsg)
	if gotBytes["opt_bytes"] != "hello" {
		t.Fatalf("expected opt_bytes='hello', got %#v", gotBytes["opt_bytes"])
	}
}

func TestAllScalarRepeatedAndMapTypes(t *testing.T) {
	msg := &p3omit.P3Message{
		SF64:      1.25,
		SF32:      2.5,
		SI64:      -100,
		SU32:      300,
		SU64:      400,
		SSi32:     -32,
		SSi64:     -64,
		SFx32:     320,
		SFx64:     640,
		SSfx32:    -320,
		SSfx64:    -640,
		OptF64:    proto.Float64(0),
		OptF32:    proto.Float32(0),
		OptI64:    proto.Int64(0),
		OptU32:    proto.Uint32(0),
		OptU64:    proto.Uint64(0),
		OptStatus: p3omit.Status_STATUS_ACTIVE.Enum(),
		RepBool:   []bool{true, false},
		RepBytes:  [][]byte{[]byte("ab")},
		RepF64:    []float64{1.5},
		RepF32:    []float32{2.5},
		RepEnum:   []p3omit.Status{p3omit.Status_STATUS_ACTIVE},
		RepU32:    []uint32{10},
		RepFx32:   []uint32{20},
		RepU64:    []uint64{30},
		RepFx64:   []uint64{40},
		RepI64:    []int64{-50},
		RepSfx64:  []int64{-60},
		MapBool:   map[bool]bool{true: false},
		MapBytes:  map[int32][]byte{-1: []byte("xy")},
		MapF64:    map[int32]float64{-2: 3.5},
		MapF32:    map[int32]float32{-3: 4.5},
		MapEnum:   map[int64]p3omit.Status{-4: p3omit.Status_STATUS_ACTIVE},
		MapU32:    map[int64]uint32{-5: 55},
		MapFx32:   map[int64]uint32{-6: 66},
		MapU64:    map[uint32]uint64{7: 77},
		MapFx64:   map[uint32]uint64{8: 88},
		MapI32:    map[uint64]int32{9: -99},
		MapI64:    map[uint64]int64{10: -100},
	}
	got := marshalObj(t, msg)
	if got["s_f64"] != float64(1.25) || got["s_f32"] != float64(2.5) || got["s_i64"] != float64(-100) ||
		got["s_u32"] != float64(300) || got["s_u64"] != float64(400) || got["s_si32"] != float64(-32) ||
		got["s_si64"] != float64(-64) || got["s_fx32"] != float64(320) || got["s_fx64"] != float64(640) ||
		got["s_sfx32"] != float64(-320) || got["s_sfx64"] != float64(-640) {
		t.Fatalf("unexpected scalar values: %#v", got)
	}
	if got["opt_f64"] != float64(0) || got["opt_f32"] != float64(0) || got["opt_i64"] != float64(0) ||
		got["opt_u32"] != float64(0) || got["opt_u64"] != float64(0) || got["opt_status"] != "STATUS_ACTIVE" {
		t.Fatalf("unexpected optional zero values: %#v", got)
	}
	if !reflect.DeepEqual(got["rep_bool"], []any{true, false}) ||
		!reflect.DeepEqual(got["rep_bytes"], []any{"ab"}) ||
		!reflect.DeepEqual(got["rep_f64"], []any{float64(1.5)}) ||
		!reflect.DeepEqual(got["rep_f32"], []any{float64(2.5)}) ||
		!reflect.DeepEqual(got["rep_enum"], []any{"STATUS_ACTIVE"}) ||
		!reflect.DeepEqual(got["rep_u32"], []any{float64(10)}) ||
		!reflect.DeepEqual(got["rep_fx32"], []any{float64(20)}) ||
		!reflect.DeepEqual(got["rep_u64"], []any{float64(30)}) ||
		!reflect.DeepEqual(got["rep_fx64"], []any{float64(40)}) ||
		!reflect.DeepEqual(got["rep_i64"], []any{float64(-50)}) ||
		!reflect.DeepEqual(got["rep_sfx64"], []any{float64(-60)}) {
		t.Fatalf("unexpected repeated values: %#v", got)
	}
	if !reflect.DeepEqual(got["map_bool"], map[string]any{"true": false}) ||
		!reflect.DeepEqual(got["map_bytes"], map[string]any{"-1": "xy"}) ||
		!reflect.DeepEqual(got["map_f64"], map[string]any{"-2": float64(3.5)}) ||
		!reflect.DeepEqual(got["map_f32"], map[string]any{"-3": float64(4.5)}) ||
		!reflect.DeepEqual(got["map_enum"], map[string]any{"-4": "STATUS_ACTIVE"}) ||
		!reflect.DeepEqual(got["map_u32"], map[string]any{"-5": float64(55)}) ||
		!reflect.DeepEqual(got["map_fx32"], map[string]any{"-6": float64(66)}) ||
		!reflect.DeepEqual(got["map_u64"], map[string]any{"7": float64(77)}) ||
		!reflect.DeepEqual(got["map_fx64"], map[string]any{"8": float64(88)}) ||
		!reflect.DeepEqual(got["map_i32"], map[string]any{"9": float64(-99)}) ||
		!reflect.DeepEqual(got["map_i64"], map[string]any{"10": float64(-100)}) {
		t.Fatalf("unexpected map values: %#v", got)
	}
}

func TestP0RedactionDisabled(t *testing.T) {
	msg := &p3noredact.P3Message{
		SecretScalar: "plain-scalar",
		SecretOpt:    proto.String("plain-opt"),
		Choice:       &p3noredact.P3Message_ChoiceSecret{ChoiceSecret: "plain-oneof"},
	}
	got := marshalObj(t, msg)
	if got["secret_scalar"] != "plain-scalar" {
		t.Fatalf("expected plain-scalar, got %#v", got["secret_scalar"])
	}
	if got["secret_opt"] != "plain-opt" {
		t.Fatalf("expected plain-opt, got %#v", got["secret_opt"])
	}
	if got["choice_secret"] != "plain-oneof" {
		t.Fatalf("expected plain-oneof, got %#v", got["choice_secret"])
	}
}

func TestP0OmitzeroBoolAndOneofZeroPreservation(t *testing.T) {
	falseMsg := &p3omit.P3Message{
		Flag:    false,
		OptFlag: proto.Bool(false),
		Choice:  &p3omit.P3Message_ChoiceInt{ChoiceInt: 0},
	}
	gotFalse := marshalObj(t, falseMsg)
	if _, exists := gotFalse["flag"]; exists {
		t.Fatalf("expected flag=false omitted when omitzero=true, got %#v", gotFalse["flag"])
	}
	if _, exists := gotFalse["secret_list"]; exists {
		t.Fatalf("expected empty secret_list omitted when omitzero=true, got %#v", gotFalse["secret_list"])
	}
	if _, exists := gotFalse["secret_map"]; exists {
		t.Fatalf("expected empty secret_map omitted when omitzero=true, got %#v", gotFalse["secret_map"])
	}
	if gotFalse["opt_flag"] != false {
		t.Fatalf("expected explicit opt_flag=false preserved, got %#v", gotFalse["opt_flag"])
	}
	if gotFalse["choice_int"] != float64(0) {
		t.Fatalf("expected explicit oneof choice_int=0 preserved under omitzero=true, got %#v", gotFalse["choice_int"])
	}

	trueMsg := &p3omit.P3Message{
		Flag:       true,
		SecretList: []string{"s"},
		SecretMap:  map[string]string{"k": "v"},
		Choice:     &p3omit.P3Message_ChoiceBool{ChoiceBool: false},
	}
	gotTrue := marshalObj(t, trueMsg)
	if gotTrue["flag"] != true {
		t.Fatalf("expected flag=true emitted when omitzero=true, got %#v", gotTrue["flag"])
	}
	if gotTrue["secret_list"] != "[REDACTED]" || gotTrue["secret_map"] != "[REDACTED]" {
		t.Fatalf("expected non-empty redacted list/map emitted as [REDACTED], got %#v", gotTrue)
	}
	if gotTrue["choice_bool"] != false {
		t.Fatalf("expected explicit oneof choice_bool=false preserved under omitzero=true, got %#v", gotTrue["choice_bool"])
	}
}

func TestP0Proto2(t *testing.T) {
	msg := &p2.P2Message{
		ReqStr:   proto.String("req"),
		OptInt:   proto.Int32(0),
		OptBool:  proto.Bool(false),
		OptBytes: []byte("b2"),
		OptKind:  p2.Kind_KIND_ONE.Enum(),
		Secret:   proto.String("hidden"),
		Details:  &p2.P2Message_Details{Note: proto.String("grp")},
		Pick:     &p2.P2Message_Pickgroup{Pickgroup: &p2.P2Message_PickGroup{Gnote: proto.String("oneof-grp")}},
		Nums:     []int32{1, 2},
		Labels:   map[int32]string{3: "three"},
		Items:    []*p2.P2Message_Items{{Title: proto.String("item1")}, nil},
	}
	got := marshalObj(t, msg)
	if got["req_str"] != "req" {
		t.Fatalf("unexpected req_str: %#v", got["req_str"])
	}
	if got["opt_int"] != float64(0) {
		t.Fatalf("unexpected opt_int: %#v", got["opt_int"])
	}
	if got["opt_bool"] != false {
		t.Fatalf("unexpected opt_bool: %#v", got["opt_bool"])
	}
	if got["opt_bytes"] != "b2" {
		t.Fatalf("unexpected opt_bytes: %#v", got["opt_bytes"])
	}
	if got["opt_kind"] != "KIND_ONE" {
		t.Fatalf("unexpected opt_kind: %#v", got["opt_kind"])
	}
	if got["secret"] != "[REDACTED]" {
		t.Fatalf("unexpected secret: %#v", got["secret"])
	}
	if !reflect.DeepEqual(got["pickgroup"], map[string]any{"gnote": "oneof-grp"}) {
		t.Fatalf("unexpected pickgroup: %#v", got["pickgroup"])
	}
	if !reflect.DeepEqual(got["items"], []any{map[string]any{"title": "item1"}, nil}) {
		t.Fatalf("unexpected repeated group items: %#v", got["items"])
	}
}

func TestP0EditionsOpenAndOpaque(t *testing.T) {
	openMsg := &edopen.EdMessage{
		ExplicitStr:    proto.String("exp"),
		ImplicitBool:   true,
		ExplicitBytes:  []byte("eb"),
		ExplicitInt:    proto.Int32(9),
		ExplicitMode:   edopen.Mode_MODE_FAST.Enum(),
		Secret:         proto.String("ed-secret"),
		DelimitedChild: &edopen.EdChild{Name: proto.String("child")},
		RegularChild:   &edopen.EdChild{Name: proto.String("reg")},
		Variant:        &edopen.EdMessage_VarDelimited{VarDelimited: &edopen.EdChild{Name: proto.String("vdel")}},
		Tags:           []string{"t"},
		Scores:         map[string]int32{"a": 1},
	}
	gotOpen := marshalObj(t, openMsg)
	if gotOpen["explicit_str"] != "exp" || gotOpen["implicit_bool"] != true || gotOpen["explicit_bytes"] != "eb" {
		t.Fatalf("unexpected edition open output: %#v", gotOpen)
	}
	if gotOpen["secret"] != "[REDACTED]" {
		t.Fatalf("expected edition open secret redacted, got %#v", gotOpen["secret"])
	}
	if !reflect.DeepEqual(gotOpen["var_delimited"], map[string]any{"name": "vdel"}) {
		t.Fatalf("expected edition open var_delimited, got %#v", gotOpen["var_delimited"])
	}
	if !reflect.DeepEqual(gotOpen["regular_child"], map[string]any{"name": "reg"}) {
		t.Fatalf("expected edition open regular_child, got %#v", gotOpen["regular_child"])
	}

	opaqueMsg := edopaque.EdMessage_builder{
		ExplicitStr:    proto.String("op-exp"),
		ImplicitBool:   true,
		ExplicitBytes:  []byte("op-eb"),
		ExplicitInt:    proto.Int32(0),
		ExplicitMode:   edopaque.Mode_MODE_FAST.Enum(),
		Secret:         proto.String("op-secret"),
		DelimitedChild: edopaque.EdChild_builder{Name: proto.String("op-child")}.Build(),
		RegularChild:   edopaque.EdChild_builder{Name: proto.String("op-reg")}.Build(),
		VarDelimited:   edopaque.EdChild_builder{Name: proto.String("op-vdel")}.Build(),
		Tags:           []string{"ot"},
		Scores:         map[string]int32{"b": 2},
	}.Build()
	gotOpaque := marshalObj(t, opaqueMsg)
	if gotOpaque["explicit_str"] != "op-exp" || gotOpaque["implicit_bool"] != true || gotOpaque["explicit_bytes"] != "op-eb" {
		t.Fatalf("unexpected edition opaque output: %#v", gotOpaque)
	}
	if _, exists := gotOpaque["implicit_str"]; exists {
		t.Fatalf("expected empty implicit_str omitted in opaque omitzero=true, got %#v", gotOpaque["implicit_str"])
	}
	if gotOpaque["explicit_int"] != float64(0) {
		t.Fatalf("expected explicit_int=0 preserved in opaque mode, got %#v", gotOpaque["explicit_int"])
	}
	if gotOpaque["secret"] != "[REDACTED]" {
		t.Fatalf("expected opaque secret redacted, got %#v", gotOpaque["secret"])
	}
	if !reflect.DeepEqual(gotOpaque["regular_child"], map[string]any{"name": "op-reg"}) {
		t.Fatalf("expected opaque regular_child, got %#v", gotOpaque["regular_child"])
	}
	if !reflect.DeepEqual(gotOpaque["var_delimited"], map[string]any{"name": "op-vdel"}) {
		t.Fatalf("expected opaque var_delimited, got %#v", gotOpaque["var_delimited"])
	}

	opaqueChildOneof := edopaque.EdMessage_builder{
		VarChild: edopaque.EdChild_builder{Name: proto.String("op-vc")}.Build(),
	}.Build()
	gotChildOneof := marshalObj(t, opaqueChildOneof)
	if !reflect.DeepEqual(gotChildOneof["var_child"], map[string]any{"name": "op-vc"}) {
		t.Fatalf("expected opaque var_child, got %#v", gotChildOneof["var_child"])
	}
}

func TestP1WKTUnificationAndNilSafety(t *testing.T) {
	fixedTime := time.Date(2026, 5, 1, 12, 30, 45, 123456789, time.UTC)
	tsStr := fixedTime.Format(time.RFC3339Nano)
	ts := timestamppb.New(fixedTime)
	dur := durationpb.New(1500 * time.Millisecond)
	st, err := structpb.NewStruct(map[string]any{"k": "v", "n": 2})
	if err != nil {
		t.Fatalf("NewStruct: %v", err)
	}
	lv, err := structpb.NewList([]any{"x", 1})
	if err != nil {
		t.Fatalf("NewList: %v", err)
	}
	loc := &latlng.LatLng{Latitude: 31.23, Longitude: 121.47}

	msg := &p3omit.P3Message{
		Subs:        []*p3omit.Sub{nil, {Val: "ok"}},
		SubMap:      map[string]*p3omit.Sub{"nil": nil, "ok": {Val: "v"}},
		Ts:          ts,
		TsList:      []*timestamppb.Timestamp{ts, nil},
		TsMap:       map[string]*timestamppb.Timestamp{"a": ts, "nil": nil},
		Dur:         dur,
		DurList:     []*durationpb.Duration{dur, nil},
		DurMap:      map[string]*durationpb.Duration{"a": dur, "nil": nil},
		Mask:        &fieldmaskpb.FieldMask{Paths: []string{"a", "b"}},
		MaskList:    []*fieldmaskpb.FieldMask{{Paths: []string{"c", "d"}}, {}, nil},
		MaskMap:     map[string]*fieldmaskpb.FieldMask{"m": {Paths: []string{"e"}}, "empty": {}, "nil": nil},
		EmptyVal:    &emptypb.Empty{},
		EmptyList:   []*emptypb.Empty{{}, nil},
		EmptyMap:    map[string]*emptypb.Empty{"e": {}, "nil": nil},
		St:          st,
		DynVal:      structpb.NewNullValue(),
		ListVal:     lv,
		DynList:     []*structpb.Value{structpb.NewStringValue("hi"), structpb.NewNullValue(), nil},
		DynMap:      map[string]*structpb.Value{"s": structpb.NewBoolValue(true), "null": structpb.NewNullValue()},
		StList:      []*structpb.Struct{st, nil},
		ListValList: []*structpb.ListValue{lv, nil},
		WStr:        wrapperspb.String("ws"),
		WI64:        wrapperspb.Int64(-64),
		WU64:        wrapperspb.UInt64(64),
		WI32:        wrapperspb.Int32(-32),
		WU32:        wrapperspb.UInt32(32),
		WF64:        wrapperspb.Double(3.5),
		WF32:        wrapperspb.Float(1.5),
		WBool:       wrapperspb.Bool(false),
		WBytes:      wrapperspb.Bytes([]byte("wb")),
		WStrList:    []*wrapperspb.StringValue{wrapperspb.String("s1"), nil},
		WI32Map:     map[string]*wrapperspb.Int32Value{"one": wrapperspb.Int32(1), "nil": nil},
		WI64List:    []*wrapperspb.Int64Value{wrapperspb.Int64(-1), nil},
		WU64List:    []*wrapperspb.UInt64Value{wrapperspb.UInt64(1), nil},
		WI32List:    []*wrapperspb.Int32Value{wrapperspb.Int32(-2), nil},
		WU32List:    []*wrapperspb.UInt32Value{wrapperspb.UInt32(2), nil},
		WF64List:    []*wrapperspb.DoubleValue{wrapperspb.Double(1.25), nil},
		WF32List:    []*wrapperspb.FloatValue{wrapperspb.Float(2.5), nil},
		WBoolList:   []*wrapperspb.BoolValue{wrapperspb.Bool(true), nil},
		WBytesList:  []*wrapperspb.BytesValue{wrapperspb.Bytes([]byte("z")), nil},
		Loc:         loc,
		LocList:     []*latlng.LatLng{loc, nil},
		LocMap:      map[string]*latlng.LatLng{"sh": loc, "nil": nil},
	}

	got := marshalObj(t, msg)

	if got["ts"] != tsStr {
		t.Fatalf("expected ts=%q, got %#v", tsStr, got["ts"])
	}
	if !reflect.DeepEqual(got["ts_list"], []any{tsStr, nil}) {
		t.Fatalf("unexpected ts_list: %#v", got["ts_list"])
	}
	if !reflect.DeepEqual(got["ts_map"], map[string]any{"a": tsStr, "nil": nil}) {
		t.Fatalf("unexpected ts_map: %#v", got["ts_map"])
	}

	if got["dur"] != "1.5s" {
		t.Fatalf("expected dur='1.5s', got %#v", got["dur"])
	}
	if !reflect.DeepEqual(got["dur_list"], []any{"1.5s", nil}) {
		t.Fatalf("unexpected dur_list: %#v", got["dur_list"])
	}
	if !reflect.DeepEqual(got["dur_map"], map[string]any{"a": "1.5s", "nil": nil}) {
		t.Fatalf("unexpected dur_map: %#v", got["dur_map"])
	}

	if !reflect.DeepEqual(got["mask"], []any{"a", "b"}) {
		t.Fatalf("unexpected mask: %#v", got["mask"])
	}
	if !reflect.DeepEqual(got["mask_list"], []any{[]any{"c", "d"}, []any{}, nil}) {
		t.Fatalf("unexpected mask_list: %#v", got["mask_list"])
	}
	if !reflect.DeepEqual(got["mask_map"], map[string]any{"m": []any{"e"}, "empty": []any{}, "nil": nil}) {
		t.Fatalf("unexpected mask_map: %#v", got["mask_map"])
	}

	if !reflect.DeepEqual(got["empty_val"], map[string]any{}) {
		t.Fatalf("unexpected empty_val: %#v", got["empty_val"])
	}
	if !reflect.DeepEqual(got["empty_list"], []any{map[string]any{}, nil}) {
		t.Fatalf("unexpected empty_list: %#v", got["empty_list"])
	}
	if !reflect.DeepEqual(got["empty_map"], map[string]any{"e": map[string]any{}, "nil": nil}) {
		t.Fatalf("unexpected empty_map: %#v", got["empty_map"])
	}

	if !reflect.DeepEqual(got["subs"], []any{nil, map[string]any{"val": "ok"}}) {
		t.Fatalf("unexpected subs (typed nil check): %#v", got["subs"])
	}
	if !reflect.DeepEqual(got["sub_map"], map[string]any{"nil": nil, "ok": map[string]any{"val": "v"}}) {
		t.Fatalf("unexpected sub_map (typed nil check): %#v", got["sub_map"])
	}

	if !reflect.DeepEqual(got["st"], map[string]any{"k": "v", "n": float64(2)}) {
		t.Fatalf("unexpected st: %#v", got["st"])
	}
	if val, exists := got["dyn_val"]; !exists || val != nil {
		t.Fatalf("expected dyn_val=nil present, got exists=%v val=%#v", exists, val)
	}
	if !reflect.DeepEqual(got["list_val"], []any{"x", float64(1)}) {
		t.Fatalf("unexpected list_val: %#v", got["list_val"])
	}
	if !reflect.DeepEqual(got["dyn_list"], []any{"hi", nil, nil}) {
		t.Fatalf("unexpected dyn_list: %#v", got["dyn_list"])
	}
	if !reflect.DeepEqual(got["st_list"], []any{map[string]any{"k": "v", "n": float64(2)}, nil}) {
		t.Fatalf("unexpected st_list: %#v", got["st_list"])
	}
	if !reflect.DeepEqual(got["list_val_list"], []any{[]any{"x", float64(1)}, nil}) {
		t.Fatalf("unexpected list_val_list: %#v", got["list_val_list"])
	}

	if got["w_str"] != "ws" || got["w_i64"] != float64(-64) || got["w_u64"] != float64(64) ||
		got["w_i32"] != float64(-32) || got["w_u32"] != float64(32) || got["w_f64"] != float64(3.5) ||
		got["w_f32"] != float64(1.5) || got["w_bool"] != false || got["w_bytes"] != "wb" {
		t.Fatalf("unexpected wrappers output: %#v", got)
	}
	if !reflect.DeepEqual(got["w_str_list"], []any{"s1", nil}) ||
		!reflect.DeepEqual(got["w_i64_list"], []any{float64(-1), nil}) ||
		!reflect.DeepEqual(got["w_u64_list"], []any{float64(1), nil}) ||
		!reflect.DeepEqual(got["w_i32_list"], []any{float64(-2), nil}) ||
		!reflect.DeepEqual(got["w_u32_list"], []any{float64(2), nil}) ||
		!reflect.DeepEqual(got["w_f64_list"], []any{float64(1.25), nil}) ||
		!reflect.DeepEqual(got["w_f32_list"], []any{float64(2.5), nil}) ||
		!reflect.DeepEqual(got["w_bool_list"], []any{true, nil}) ||
		!reflect.DeepEqual(got["w_bytes_list"], []any{"z", nil}) {
		t.Fatalf("unexpected wrapper lists: %#v", got)
	}
	if !reflect.DeepEqual(got["w_i32_map"], map[string]any{"one": float64(1), "nil": nil}) {
		t.Fatalf("unexpected w_i32_map: %#v", got["w_i32_map"])
	}

	wantLoc := map[string]any{"latitude": float64(31.23), "longitude": float64(121.47)}
	if !reflect.DeepEqual(got["loc"], wantLoc) {
		t.Fatalf("unexpected loc: %#v", got["loc"])
	}
	if !reflect.DeepEqual(got["loc_list"], []any{wantLoc, nil}) {
		t.Fatalf("unexpected loc_list: %#v", got["loc_list"])
	}
	if !reflect.DeepEqual(got["loc_map"], map[string]any{"sh": wantLoc, "nil": nil}) {
		t.Fatalf("unexpected loc_map: %#v", got["loc_map"])
	}
}

func TestP1DeprecatedOptionAndNestedEnum(t *testing.T) {
	topEnum := marshalObj(t, p3def.Status_STATUS_ACTIVE)
	if topEnum["name"] != "STATUS_ACTIVE" || topEnum["value"] != float64(1) {
		t.Fatalf("unexpected top-level enum object: %#v", topEnum)
	}

	nestedEnum := marshalObj(t, p3def.P3Message_NESTED_TWO)
	if nestedEnum["name"] != "NESTED_TWO" || nestedEnum["value"] != float64(2) {
		t.Fatalf("unexpected nested enum object: %#v", nestedEnum)
	}

	defMsg := &p3def.P3Message{
		DepScalar:    "ds",
		DepOpt:       proto.String("do"),
		DepList:      []string{"dl"},
		DepMap:       map[string]string{"dk": "dv"},
		Choice:       &p3def.P3Message_ChoiceDep{ChoiceDep: "cd"},
		DepOnlyOneof: &p3def.P3Message_DepOnlyStr{DepOnlyStr: "dos"},
	}
	gotDef := marshalObj(t, defMsg)
	if gotDef["dep_scalar"] != "ds" || gotDef["dep_opt"] != "do" || gotDef["choice_dep"] != "cd" || gotDef["dep_only_str"] != "dos" {
		t.Fatalf("expected deprecated fields emitted by default, got: %#v", gotDef)
	}
	if !reflect.DeepEqual(gotDef["dep_list"], []any{"dl"}) {
		t.Fatalf("expected dep_list emitted by default, got: %#v", gotDef["dep_list"])
	}

	skipMsg := &p3skipdep.P3Message{
		Text:         "keep",
		DepScalar:    "ds",
		DepOpt:       proto.String("do"),
		DepList:      []string{"dl"},
		DepMap:       map[string]string{"dk": "dv"},
		Choice:       &p3skipdep.P3Message_ChoiceDep{ChoiceDep: "cd"},
		DepOnlyOneof: &p3skipdep.P3Message_DepOnlyStr{DepOnlyStr: "dos"},
	}
	gotSkip := marshalObj(t, skipMsg)
	if gotSkip["text"] != "keep" {
		t.Fatalf("expected non-deprecated field kept, got: %#v", gotSkip)
	}
	for _, k := range []string{"dep_scalar", "dep_opt", "dep_list", "dep_map", "choice_dep", "dep_only_str"} {
		if _, exists := gotSkip[k]; exists {
			t.Fatalf("expected deprecated field %s skipped when skip_deprecated=true, got %#v", k, gotSkip[k])
		}
	}
}
`

func compileDescriptorSet(t *testing.T, protocBin string, protoName string, protoContent string) *descriptorpb.FileDescriptorSet {
	t.Helper()
	dir := t.TempDir()
	latlngDir := filepath.Join(dir, "google", "type")
	if err := os.MkdirAll(latlngDir, 0o755); err != nil {
		t.Fatalf("mkdir latlng failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(latlngDir, "latlng.proto"), []byte(latlngProtoSpec), 0o600); err != nil {
		t.Fatalf("write latlng.proto failed: %v", err)
	}
	protoPath := filepath.Join(dir, protoName)
	descPath := filepath.Join(dir, "desc.pb")
	if err := os.WriteFile(protoPath, []byte(protoContent), 0o600); err != nil {
		t.Fatalf("write proto failed: %v", err)
	}
	cmd := exec.Command(protocBin, "--include_imports", "--descriptor_set_out="+descPath, "-I"+dir, protoName)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("protoc failed for %s: %v\n%s", protoName, err, string(out))
	}
	raw, err := os.ReadFile(descPath)
	if err != nil {
		t.Fatalf("read descriptor set failed: %v", err)
	}
	var fds descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(raw, &fds); err != nil {
		t.Fatalf("unmarshal descriptor set failed: %v", err)
	}
	return &fds
}

func runBothGenerators(t *testing.T, protocBin string, protoName string, protoContent string, goImportPkg string, goPkgName string, extraParams string) map[string]string {
	t.Helper()
	fds := compileDescriptorSet(t, protocBin, protoName, protoContent)
	for _, fd := range fds.File {
		if fd.GetName() == protoName {
			if fd.Options == nil {
				fd.Options = &descriptorpb.FileOptions{}
			}
			fd.Options.GoPackage = proto.String(goImportPkg + ";" + goPkgName)
		}
	}

	out := make(map[string]string)

	goParams := "paths=source_relative"
	if strings.Contains(extraParams, "default_api_level=API_OPAQUE") {
		goParams += ",default_api_level=API_OPAQUE"
	}
	goReq := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{protoName},
		Parameter:      proto.String(goParams),
		ProtoFile:      fds.File,
	}
	goGen, err := protogen.Options{}.New(goReq)
	if err != nil {
		t.Fatalf("protogen.New (go) failed: %v", err)
	}
	for _, f := range goGen.Files {
		if f.Generate {
			gengo.GenerateFile(goGen, f)
		}
	}
	goResp := goGen.Response()
	if goResp.GetError() != "" {
		t.Fatalf("gengo error: %s", goResp.GetError())
	}
	for _, f := range goResp.File {
		out[f.GetName()] = f.GetContent()
	}

	zlParams := "paths=source_relative"
	if extraParams != "" {
		zlParams += "," + extraParams
	}
	zlReq := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{protoName},
		Parameter:      proto.String(zlParams),
		ProtoFile:      fds.File,
	}
	opts, pOpts := newTestProtogenOptions()
	zlGen, err := pOpts.New(zlReq)
	if err != nil {
		t.Fatalf("protogen.Options.New (zerolog) failed: %v", err)
	}
	if err := Run(opts)(zlGen); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	zlResp := zlGen.Response()
	if zlResp.GetError() != "" {
		t.Fatalf("zerolog response error: %s", zlResp.GetError())
	}
	for _, f := range zlResp.File {
		out[f.GetName()] = f.GetContent()
	}
	return out
}

func TestEndToEndCompileAndRun(t *testing.T) {
	protocBin, err := exec.LookPath("protoc")
	if err != nil {
		t.Skip("protoc not found in PATH")
	}

	workDir := t.TempDir()

	exampleMod, err := os.ReadFile(filepath.Join("..", "..", "example", "go.mod"))
	if err != nil {
		t.Fatalf("read example/go.mod failed: %v", err)
	}
	exampleSum, err := os.ReadFile(filepath.Join("..", "..", "example", "go.sum"))
	if err != nil {
		t.Fatalf("read example/go.sum failed: %v", err)
	}

	modLines := strings.Split(string(exampleMod), "\n")
	var filtered []string
	for _, line := range modLines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "module ") {
			filtered = append(filtered, "module testmod")
			continue
		}
		if strings.HasPrefix(trimmed, "replace ") {
			continue
		}
		filtered = append(filtered, line)
	}
	if err := os.WriteFile(filepath.Join(workDir, "go.mod"), []byte(strings.Join(filtered, "\n")), 0o600); err != nil {
		t.Fatalf("write go.mod failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workDir, "go.sum"), exampleSum, 0o600); err != nil {
		t.Fatalf("write go.sum failed: %v", err)
	}

	variants := []struct {
		dir    string
		spec   string
		oldPkg string
		params string
	}{
		{dir: "p3def", spec: proto3Spec, oldPkg: "package p3;", params: ""},
		{dir: "p3noredact", spec: proto3Spec, oldPkg: "package p3;", params: "debug_redact=false"},
		{dir: "p3omit", spec: proto3Spec, oldPkg: "package p3;", params: "omitzero=true"},
		{dir: "p3skipdep", spec: proto3Spec, oldPkg: "package p3;", params: "omitzero=true,skip_deprecated=true"},
		{dir: "p2", spec: proto2Spec, oldPkg: "package p2;", params: ""},
		{dir: "edopen", spec: edition2023Spec, oldPkg: "package ed;", params: ""},
		{dir: "edopaque", spec: edition2023Spec, oldPkg: "package ed;", params: "omitzero=true,default_api_level=API_OPAQUE"},
	}

	for _, v := range variants {
		pkgDir := filepath.Join(workDir, v.dir)
		if err := os.MkdirAll(pkgDir, 0o755); err != nil {
			t.Fatalf("mkdir %s failed: %v", v.dir, err)
		}
		spec := strings.Replace(v.spec, v.oldPkg, "package "+v.dir+";", 1)
		files := runBothGenerators(t, protocBin, v.dir+".proto", spec, "testmod/"+v.dir, v.dir, v.params)
		for name, content := range files {
			if err := os.WriteFile(filepath.Join(pkgDir, filepath.Base(name)), []byte(content), 0o600); err != nil {
				t.Fatalf("write generated file %s failed: %v", name, err)
			}
		}
	}

	verifyDir := filepath.Join(workDir, "verify")
	if err := os.MkdirAll(verifyDir, 0o755); err != nil {
		t.Fatalf("mkdir verify failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(verifyDir, "verify_test.go"), []byte(runtimeVerifyTestSrc), 0o600); err != nil {
		t.Fatalf("write verify_test.go failed: %v", err)
	}

	cmd := exec.Command("go", "test", "-v", "./verify")
	cmd.Dir = workDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated code test failed: %v\n%s", err, string(out))
	}
}
