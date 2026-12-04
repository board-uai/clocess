package files

type deleteFileDTO struct {
	FileID int32 `json:"file_id"`
}

type downloadFileDTO struct {
	FileID int32 `query:"file_id"`
}
