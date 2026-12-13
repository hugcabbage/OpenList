package sonicbit

import (
	"github.com/OpenListTeam/OpenList/v4/internal/driver"
	"github.com/OpenListTeam/OpenList/v4/internal/op"
)

type Addition struct {
	driver.RootPath

	Email    string `json:"email" required:"false" help:"SonicBit account email, used when sb_jwt is empty"`
	Password string `json:"password" required:"false" help:"SonicBit account password, used with email"`
	SBJWT    string `json:"sb_jwt" required:"false" help:"sb_jwt cookie value from my.sonicbit.net, preferred to avoid rotating the session"`
}

var config = driver.Config{
	Name:        "SonicBit",
	DefaultRoot: "/",
}

func init() {
	op.RegisterDriver(func() driver.Driver {
		return &SonicBit{}
	})
}
