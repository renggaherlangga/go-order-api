package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/renggaherlangga/go-order-api/internal/apperror"
)

const (
	maxBodyBytes = 1 << 20
	defaultLimit = 20
	maxLimit     = 100
	maxPage      = 10_000
)

// DecodeJSON reads one JSON object from the request body into dst. Unknown
// fields are rejected, so a typo such as "prise" fails loudly instead of being
// ignored.
func DecodeJSON(c *gin.Context, dst any) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var (
			tooLarge  *http.MaxBytesError
			typeError *json.UnmarshalTypeError
		)
		switch {
		case errors.Is(err, io.EOF):
			return apperror.Invalid("invalid_json", "request body is empty")
		case errors.As(err, &tooLarge):
			return apperror.Invalid("invalid_json", "request body is larger than 1 MB")
		case errors.As(err, &typeError) && typeError.Field != "":
			v := apperror.Validation{}
			v.Add(typeError.Field, "has the wrong type")
			return v.Err()
		default:
			return apperror.Invalid("invalid_json", "request body is not valid JSON: "+strings.TrimPrefix(err.Error(), "json: "))
		}
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return apperror.Invalid("invalid_json", "request body must contain a single JSON object")
	}
	return nil
}

// ParseID reads a positive integer path parameter.
func ParseID(c *gin.Context, name string) (int64, error) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || id < 1 {
		return 0, apperror.Invalid("invalid_id", name+" must be a positive integer")
	}
	return id, nil
}

// ParsePage reads the page and limit query parameters.
func ParsePage(c *gin.Context) (page, limit int, err error) {
	page, limit = 1, defaultLimit
	var v apperror.Validation

	if s := c.Query("page"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > maxPage {
			v.Add("page", fmt.Sprintf("must be between 1 and %d", maxPage))
		} else {
			page = n
		}
	}
	if s := c.Query("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > maxLimit {
			v.Add("limit", fmt.Sprintf("must be between 1 and %d", maxLimit))
		} else {
			limit = n
		}
	}
	return page, limit, v.Err()
}
