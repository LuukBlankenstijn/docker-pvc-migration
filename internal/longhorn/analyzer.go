package longhorn

import (
	"fmt"
	"strings"

	"github.com/LuukBlankenstijn/docker-pvc-migration/internal/compose"
	"github.com/LuukBlankenstijn/docker-pvc-migration/internal/types"
)

type Analyzer struct {
	composeParser *compose.Parser
}

type VolumeAccessInfo struct {
	VolumeName     string
	UsedByServices []string
	IsShared       bool
	AccessMode     string // ReadWriteOnce or ReadWriteMany
}

func NewAnalyzer() *Analyzer {
	return &Analyzer{
		composeParser: compose.NewParser(),
	}
}

func (a *Analyzer) AnalyzeVolumeAccess(directory string) (map[string]*VolumeAccessInfo, error) {
	// Find and parse docker-compose file
	composeFile, err := a.composeParser.FindComposeFile(directory)
	if err != nil {
		return nil, fmt.Errorf("no compose file found: %v", err)
	}

	fmt.Printf("Analyzing volume usage in compose file: %s\n", composeFile)

	compose, err := a.composeParser.ParseComposeFile(composeFile)
	if err != nil {
		return nil, fmt.Errorf("failed to parse compose file: %v", err)
	}

	// Extract volume mappings
	volumeMappings := a.composeParser.ExtractVolumeMappings(compose)

	// Analyze which volumes are used by multiple services
	volumeUsage := make(map[string]*VolumeAccessInfo)

	for _, mapping := range volumeMappings {
		if _, exists := volumeUsage[mapping.VolumeName]; !exists {
			volumeUsage[mapping.VolumeName] = &VolumeAccessInfo{
				VolumeName:     mapping.VolumeName,
				UsedByServices: []string{},
				IsShared:       false,
				AccessMode:     "ReadWriteOnce", // Default
			}
		}

		volumeUsage[mapping.VolumeName].UsedByServices = append(
			volumeUsage[mapping.VolumeName].UsedByServices,
			mapping.ServiceName,
		)
	}

	// Determine access modes based on usage
	for volumeName, info := range volumeUsage {
		if len(info.UsedByServices) > 1 {
			info.IsShared = true
			info.AccessMode = "ReadWriteMany"
			fmt.Printf("  📁 Volume '%s' is shared by services: %s → ReadWriteMany\n",
				volumeName, strings.Join(info.UsedByServices, ", "))
		} else {
			fmt.Printf("  📄 Volume '%s' used by single service: %s → ReadWriteOnce\n",
				volumeName, info.UsedByServices[0])
		}
	}

	return volumeUsage, nil
}

func (a *Analyzer) UpdatePVCsWithAccessModes(pvcs []*types.PVCInfo, volumeAccess map[string]*VolumeAccessInfo) {
	fmt.Println("\nUpdating PVCs with appropriate access modes...")

	for _, pvc := range pvcs {
		// Try to match PVC to volume access info
		accessInfo := a.findAccessInfoForPVC(pvc, volumeAccess)
		if accessInfo != nil {
			pvc.AccessMode = accessInfo.AccessMode
			pvc.IsShared = accessInfo.IsShared
			pvc.UsedByServices = accessInfo.UsedByServices

			if accessInfo.IsShared {
				fmt.Printf("  🔗 PVC '%s' → %s (shared by: %s)\n",
					pvc.Name, accessInfo.AccessMode, strings.Join(accessInfo.UsedByServices, ", "))
			} else {
				fmt.Printf("  📄 PVC '%s' → %s\n", pvc.Name, accessInfo.AccessMode)
			}
		} else {
			// Default to ReadWriteOnce if no match found
			pvc.AccessMode = "ReadWriteOnce"
			pvc.IsShared = false
			fmt.Printf("  ❓ PVC '%s' → ReadWriteOnce (no compose match found)\n", pvc.Name)
		}
	}
}

func (a *Analyzer) findAccessInfoForPVC(pvc *types.PVCInfo, volumeAccess map[string]*VolumeAccessInfo) *VolumeAccessInfo {
	// Try direct match first
	if info, exists := volumeAccess[pvc.Name]; exists {
		return info
	}

	// Try matching by removing namespace prefix
	cleanName := pvc.Name
	if strings.Contains(pvc.Name, "-") {
		parts := strings.Split(pvc.Name, "-")
		if len(parts) > 1 {
			cleanName = strings.Join(parts[1:], "-")
		}
	}

	if info, exists := volumeAccess[cleanName]; exists {
		return info
	}

	// Try fuzzy matching
	for volumeName, info := range volumeAccess {
		if a.namesMatch(pvc.Name, volumeName) {
			return info
		}
	}

	return nil
}

func (a *Analyzer) namesMatch(pvcName, volumeName string) bool {
	// Convert to lowercase for comparison
	pvcLower := strings.ToLower(pvcName)
	volumeLower := strings.ToLower(volumeName)

	// Direct match
	if pvcLower == volumeLower {
		return true
	}

	// Check if PVC contains volume name
	if strings.Contains(pvcLower, volumeLower) {
		return true
	}

	// Check with separator variations
	pvcParts := strings.FieldsFunc(pvcLower, func(r rune) bool {
		return r == '-' || r == '_'
	})
	volumeParts := strings.FieldsFunc(volumeLower, func(r rune) bool {
		return r == '-' || r == '_'
	})

	// Check if any volume parts match PVC parts
	for _, vPart := range volumeParts {
		for _, pPart := range pvcParts {
			if vPart == pPart && len(vPart) > 2 { // Only match meaningful parts
				return true
			}
		}
	}

	return false
}
