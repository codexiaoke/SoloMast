package webspec

import "strconv"

// Command returns arguments for an unprivileged runtime without a shell.
func (p Plan) Command() []string {
	v := p.Spec
	file := "./" + v.Entry
	args := map[string][]string{
		"php":    {"php", "-S", "127.0.0.1:" + strconv.Itoa(v.Port), "-t", "."},
		"java":   {"java", "-jar", file},
		"node":   {"node", file},
		"python": {"python3", file},
		"go":     {file},
		"dotnet": {"dotnet", file},
	}[v.Type]
	if v.Mode == "docker" && v.Type == "php" {
		args[2] = "0.0.0.0:" + strconv.Itoa(v.Port)
	}
	return append(args, v.Args...)
}

// Image restricts runtime sources to official language repositories.
func (p Plan) Image() string {
	v := p.Spec
	return map[string]string{"php": "php", "java": "eclipse-temurin", "node": "node", "python": "python", "go": "golang", "dotnet": "mcr.microsoft.com/dotnet/aspnet"}[v.Type] + ":" + v.Version
}
