package main

import (
	"bytes"
	"flag"
	"io"
	"os"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"

	"github.com/sishui/protoc-gen-zerolog/internal/plugin"
)

func runMainCapture(t *testing.T, args []string, stdinData []byte) []byte {
	t.Helper()

	origArgs := os.Args
	origStdin := os.Stdin
	origStdout := os.Stdout
	origFlag := flag.CommandLine
	defer func() {
		os.Args = origArgs
		os.Stdin = origStdin
		os.Stdout = origStdout
		flag.CommandLine = origFlag
	}()

	flag.CommandLine = flag.NewFlagSet(args[0], flag.ContinueOnError)
	os.Args = args

	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe stdin failed: %v", err)
	}
	if _, err := inW.Write(stdinData); err != nil {
		t.Fatalf("write stdin failed: %v", err)
	}
	inW.Close()
	os.Stdin = inR
	defer inR.Close()

	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe stdout failed: %v", err)
	}
	os.Stdout = outW

	outCh := make(chan []byte, 1)
	go func() {
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, outR)
		outCh <- buf.Bytes()
	}()

	main()
	outW.Close()
	out := <-outCh
	outR.Close()
	return out
}

func TestMainVersionFlag(t *testing.T) {
	for _, arg := range []string{"--version", "-version"} {
		out := string(runMainCapture(t, []string{"protoc-gen-zerolog", arg}, nil))
		want := "protoc-gen-zerolog " + plugin.GetVersion() + "\n"
		if out != want {
			t.Fatalf("for %s: got %q, want %q", arg, out, want)
		}
	}
}

func TestMainCodeGeneration(t *testing.T) {
	fd := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("cli.proto"),
		Package: proto.String("cli"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("example.com/cli;cli"),
		},
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name: proto.String("CliMsg"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{
						Name:     proto.String("name"),
						Number:   proto.Int32(1),
						Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
						Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
						JsonName: proto.String("name"),
					},
					{
						Name:     proto.String("secret"),
						Number:   proto.Int32(2),
						Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
						Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
						JsonName: proto.String("secret"),
						Options:  &descriptorpb.FieldOptions{DebugRedact: proto.Bool(true)},
					},
					{
						Name:     proto.String("old_field"),
						Number:   proto.Int32(3),
						Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
						Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
						JsonName: proto.String("oldField"),
						Options:  &descriptorpb.FieldOptions{Deprecated: proto.Bool(true)},
					},
				},
			},
		},
	}

	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"cli.proto"},
		Parameter:      proto.String("paths=source_relative,omitzero=true,debug_redact=true,skip_deprecated=true"),
		ProtoFile:      []*descriptorpb.FileDescriptorProto{fd},
	}
	rawReq, err := proto.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request failed: %v", err)
	}

	rawResp := runMainCapture(t, []string{"protoc-gen-zerolog"}, rawReq)
	var resp pluginpb.CodeGeneratorResponse
	if err := proto.Unmarshal(rawResp, &resp); err != nil {
		t.Fatalf("unmarshal response failed: %v", err)
	}
	if resp.GetError() != "" {
		t.Fatalf("unexpected plugin error: %s", resp.GetError())
	}
	if len(resp.File) != 1 || resp.File[0].GetName() != "cli.pb.zerolog.go" {
		t.Fatalf("unexpected generated files: %+v", resp.File)
	}
	content := resp.File[0].GetContent()
	if !strings.Contains(content, `if x.Name != ""`) {
		t.Fatalf("expected omitzero condition in generated code:\n%s", content)
	}
	if !strings.Contains(content, `"[REDACTED]"`) {
		t.Fatalf("expected debug_redact in generated code:\n%s", content)
	}
	if strings.Contains(content, "old_field") {
		t.Fatalf("expected deprecated old_field skipped:\n%s", content)
	}
}
