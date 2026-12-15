package authhttp

func isPlatformAdminRole(role string) bool {
	switch role {
	case "platform_admin":
		return true
	default:
		return false
	}
}
