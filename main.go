package main

import (
	"context"
	"fmt"
)

func main() {
	ctx := context.Background()
	testMinioFlow(ctx)
	fmt.Println("===================================")
	testOIDC(ctx)
}
