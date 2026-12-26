package cloud

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"

	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss"
	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss/credentials"
)

type bucketStore struct {
	client *oss.Client
	bucket string
}

func FromEnv() (Store, error) {
	region, bucket := os.Getenv("OSS_REGION"), os.Getenv("OSS_BUCKET")
	valid := regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)
	if !valid.MatchString(region) || !valid.MatchString(bucket) {
		return nil, errors.New("invalid OSS_REGION or OSS_BUCKET")
	}
	provider := credentials.NewEnvironmentVariableCredentialsProvider()
	if os.Getenv("OSS_USE_ROLE") == "true" {
		provider = credentials.NewEcsRoleCredentialsProvider()
	} else if os.Getenv("OSS_ACCESS_KEY_ID") == "" || os.Getenv("OSS_ACCESS_KEY_SECRET") == "" {
		return nil, errors.New("missing OSS credentials")
	}
	cfg := oss.LoadDefaultConfig().WithRegion(region).WithCredentialsProvider(provider).WithUseInternalEndpoint(os.Getenv("OSS_INTERNAL") == "true")
	return &bucketStore{oss.NewClient(cfg), bucket}, nil
}
func storageError(err error) error {
	var se *oss.ServiceError
	if errors.As(err, &se) {
		return fmt.Errorf("OSS 请求失败（%s）", se.Code)
	}
	return errors.New("无法连接 OSS，请检查网络、地域和授权")
}
func (b *bucketStore) Put(ctx context.Context, key, path string) error {
	st, err := os.Stat(path)
	if err != nil || st.Size() == 0 {
		return errors.New("没有可上传的视频")
	}
	u := b.client.NewUploader(func(o *oss.UploaderOptions) { o.PartSize = 8 << 20; o.ParallelNum = 2 })
	_, err = u.UploadFile(ctx, &oss.PutObjectRequest{Bucket: &b.bucket, Key: &key, Acl: oss.ObjectACLPrivate, ContentType: oss.Ptr("video/mp4"), ContentDisposition: oss.Ptr("inline")}, path)
	if err != nil {
		return storageError(err)
	}
	return nil
}
func (b *bucketStore) Verify(ctx context.Context, key string, want *Receipt) error {
	meta, err := b.client.HeadObject(ctx, &oss.HeadObjectRequest{Bucket: &b.bucket, Key: &key})
	if err != nil {
		return storageError(err)
	}
	if want.Size <= 0 || meta.ContentLength != want.Size || oss.ToString(meta.HashCRC64) != strconv.FormatUint(want.CRC64, 10) {
		return errors.New("OSS 文件大小或 CRC64 校验失败")
	}
	res, err := b.client.GetObject(ctx, &oss.GetObjectRequest{Bucket: &b.bucket, Key: &key, Range: oss.Ptr("bytes=0-11"), IfMatch: meta.ETag})
	if err != nil {
		return storageError(err)
	}
	defer res.Body.Close()
	var header [12]byte
	if _, err := io.ReadFull(res.Body, header[:]); err != nil || string(header[4:8]) != "ftyp" {
		return errors.New("OSS 视频读取校验失败")
	}
	return nil
}
func (b *bucketStore) Open(ctx context.Context, key string) (io.ReadSeekCloser, error) {
	return b.client.OpenFile(ctx, b.bucket, key)
}
