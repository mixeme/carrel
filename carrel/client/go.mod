module carrel.dev/carrel/client

go 1.27

toolchain go1.27.4

require (
	carrel.dev/carrel/server v0.0.0
	github.com/mixeme/typecase v0.0.0-00010101000000-000000000000
	golang.org/x/net v0.65.0
)

require golang.org/x/text v0.45.0 // indirect

replace carrel.dev/carrel/server => ../server

replace github.com/mixeme/typecase => ../../../typecase

tool github.com/mixeme/typecase/cmd/frame2go
