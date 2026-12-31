//go:build !windows

package hostagent

import "os"

const exeSuffix = ""

func secureGrantDir(_ string, info os.FileInfo) bool { return info.Mode().Perm()&0077 == 0 }
func privateGrant(_ *os.File, info os.FileInfo) bool { return info.Mode().Perm()&0077 == 0 }
func coreEnvironment(dir string) []string            { return []string{"HOME=" + dir, "TMPDIR=" + dir} }
