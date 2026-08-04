package oci

import (
	"fmt"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/manager"
	"github.com/oracle/oci-go-sdk/v65/common"
)

func WrapUpdateError(err error) error {
	if err == nil {
		return nil
	}
	if serviceError, ok := common.IsServiceError(err); ok && serviceError.GetHTTPStatusCode() == 412 {
		return fmt.Errorf("%w: %v", manager.ErrConflict, err)
	}
	return err
}
