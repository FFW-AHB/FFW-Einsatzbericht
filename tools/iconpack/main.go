// Package main writes an ICNS icon containing PNG representations using only Go.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 4 || len(os.Args)%2 != 0 {
		panic("usage: iconpack OUT TYPE PNG [TYPE PNG ...]")
	}
	var b bytes.Buffer
	for i := 2; i < len(os.Args); i += 2 {
		typ := os.Args[i]
		if len(typ) != 4 {
			panic("invalid ICNS type")
		}
		p, e := os.ReadFile(os.Args[i+1])
		if e != nil {
			panic(e)
		}
		b.WriteString(typ)
		_ = binary.Write(&b, binary.BigEndian, uint32(len(p)+8))
		b.Write(p)
	}
	var out bytes.Buffer
	out.WriteString("icns")
	_ = binary.Write(&out, binary.BigEndian, uint32(b.Len()+8))
	out.Write(b.Bytes())
	if e := os.WriteFile(os.Args[1], out.Bytes(), 0644); e != nil {
		panic(e)
	}
	fmt.Println(os.Args[1])
}
