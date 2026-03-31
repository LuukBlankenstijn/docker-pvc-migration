package kubernetes

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/LuukBlankenstijn/docker-pvc-migration/internal/types"
	"k8s.io/apimachinery/pkg/util/yaml"
)

type Parser struct{}

func NewParser() *Parser {
	return &Parser{}
}

func (p *Parser) GetInUsePVCs(namespace string) (map[string]string, error) {
	cmd := exec.Command("kubectl", "get", "pods", "-n", namespace, "-o", "json")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to fetch pods: %v", err)
	}

	var podList struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Spec struct {
				Volumes []struct {
					PersistentVolumeClaim *struct {
						ClaimName string `json:"claimName"`
					} `json:"persistentVolumeClaim"`
				} `json:"volumes"`
			} `json:"spec"`
			Status struct {
				Phase string `json:"phase"`
			} `json:"status"`
		} `json:"items"`
	}

	if err := json.Unmarshal(output, &podList); err != nil {
		return nil, fmt.Errorf("failed to parse pod list: %v", err)
	}

	inUse := make(map[string]string)
	for _, pod := range podList.Items {
		// Only care about pods that are actually running or pending (might be trying to mount)
		if pod.Status.Phase == "Succeeded" || pod.Status.Phase == "Failed" {
			continue
		}

		for _, vol := range pod.Spec.Volumes {
			if vol.PersistentVolumeClaim != nil && vol.PersistentVolumeClaim.ClaimName != "" {
				inUse[vol.PersistentVolumeClaim.ClaimName] = pod.Metadata.Name
			}
		}
	}

	return inUse, nil
}

func (p *Parser) IsPVCInUse(namespace, pvcName string) (bool, string, error) {
	inUseMap, err := p.GetInUsePVCs(namespace)
	if err != nil {
		return false, "", err
	}

	if podName, inUse := inUseMap[pvcName]; inUse {
		return true, podName, nil
	}

	return false, "", nil
}

func (p *Parser) FetchExistingPVCs(namespace string) ([]*types.PVCInfo, error) {
	fmt.Printf("Fetching existing PVCs from namespace %s...\n", namespace)

	cmd := exec.Command("kubectl", "get", "pvc", "-n", namespace, "-o", "json")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to fetch PVCs: %v", err)
	}

	var pvcList struct {
		Items []struct {
			Metadata struct {
				Name      string `json:"name"`
				Namespace string `json:"namespace"`
			} `json:"metadata"`
			Spec struct {
				Resources struct {
					Requests struct {
						Storage string `json:"storage"`
					} `json:"requests"`
				} `json:"resources"`
			} `json:"spec"`
		} `json:"items"`
	}

	if err := json.Unmarshal(output, &pvcList); err != nil {
		return nil, fmt.Errorf("failed to parse PVC list: %v", err)
	}

	var pvcs []*types.PVCInfo
	for _, item := range pvcList.Items {
		pvcs = append(pvcs, &types.PVCInfo{
			Name:          item.Metadata.Name,
			Namespace:     item.Metadata.Namespace,
			RequestedSize: item.Spec.Resources.Requests.Storage,
			IsExisting:    true,
		})
	}

	return pvcs, nil
}

func (p *Parser) ParseYAMLFiles(directory string) ([]*types.PVCInfo, error) {
	var pvcs []*types.PVCInfo

	err := filepath.Walk(directory, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !strings.HasSuffix(path, ".yaml") && !strings.HasSuffix(path, ".yml") {
			return nil
		}

		filePVCs, err := p.parseYAMLFile(path)
		if err != nil {
			return err
		}

		pvcs = append(pvcs, filePVCs...)
		return nil
	})

	return pvcs, err
}

func (p *Parser) parseYAMLFile(filename string) ([]*types.PVCInfo, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var pvcs []*types.PVCInfo
	decoder := yaml.NewYAMLToJSONDecoder(file)

	for {
		var obj map[string]interface{}
		err := decoder.Decode(&obj)
		if err != nil {
			break // End of file or error
		}

		if kind, ok := obj["kind"].(string); ok && kind == "PersistentVolumeClaim" {
			if pvc := p.parsePVCFromObject(obj); pvc != nil {
				pvcs = append(pvcs, pvc)
			}
		}
	}

	return pvcs, nil
}

func (p *Parser) parsePVCFromObject(obj map[string]interface{}) *types.PVCInfo {
	metadata, ok := obj["metadata"].(map[string]interface{})
	if !ok {
		return nil
	}

	name, ok := metadata["name"].(string)
	if !ok {
		return nil
	}

	namespace := "default"
	if ns, ok := metadata["namespace"].(string); ok {
		namespace = ns
	}

	spec, ok := obj["spec"].(map[string]interface{})
	if !ok {
		return nil
	}

	resources, ok := spec["resources"].(map[string]interface{})
	if !ok {
		return nil
	}

	requests, ok := resources["requests"].(map[string]interface{})
	if !ok {
		return nil
	}

	storage, ok := requests["storage"].(string)
	if !ok {
		return nil
	}

	return &types.PVCInfo{
		Name:          name,
		Namespace:     namespace,
		RequestedSize: storage,
	}
}
