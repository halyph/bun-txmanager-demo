package bundb

import (
	"fmt"

	"github.com/uptrace/bun"

	"example.com/txdemo/pkg/db"
)

type bunTx struct {
	bun.Tx
}

func Extract(conn db.Conn) bun.IDB {
	switch t := conn.(type) {
	case *bunTx:
		return t
	case *bun.DB:
		return t
	}

	panic(fmt.Sprintf("invalid conn type: %T, expected *bunTx or *bun.DB", conn))
}
