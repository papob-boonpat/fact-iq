package memory

import "factiq/internal/domain"

// demoAccounts are public demonstration logins (the password is shown on the
// login screen). They must not exist in a production data store.
var demoAccounts = map[string]domain.Account{
	"admin": {
		PasswordHash: "pbkdf2-sha256$600000$UQI3M+xiHhy527tZ7geDmg$WLBbeXjO+l4DKNrij/f5pVY+U0C4+lDCwyDq5o8v1es",
		User: domain.User{
			Username:    "admin",
			DisplayName: "ผู้จัดการโรงงาน",
			Initials:    "ผจ",
			Role:        domain.RoleAdmin,
			RoleLabel:   "ผู้บริหาร · หัวหน้างาน",
			CanViewPII:  true,
		},
	},
	"viewer": {
		PasswordHash: "pbkdf2-sha256$600000$3D2yDNZ8x7aog1qmVkUxfg$nIS8JN1rmNp3mrrvfEZreHaM1Xb1si/g/RxubRQbjeI",
		User: domain.User{
			Username:    "viewer",
			DisplayName: "ผู้ตรวจสอบภายนอก",
			Initials:    "ผต",
			Role:        domain.RoleViewer,
			RoleLabel:   "ผู้ชม (PDPA Masked)",
			CanViewPII:  false,
		},
	},
}
