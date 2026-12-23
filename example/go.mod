module github.com/sishui/protoc-gen-zerolog/example

go 1.24.0

replace github.com/sishui/protoc-gen-zerolog => ../

require (
	github.com/rs/zerolog v1.34.0
	google.golang.org/genproto v0.0.0-20240116215550-a9fa1716bcac
	google.golang.org/protobuf v1.36.6
)

require (
	github.com/mattn/go-colorable v0.1.14 // indirect
	github.com/mattn/go-isatty v0.0.20 // indirect
	golang.org/x/sys v0.38.0 // indirect
)
