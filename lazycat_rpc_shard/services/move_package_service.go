package services

import (
	"context"
	"encoding/base64"
	"fmt"

	commonCtx "github.com/alphabatem/common/context"
	"github.com/hxuan190/guppy_rpc/dto"
	pb "github.com/hxuan190/guppy_rpc/proto/sui/rpc/v2"
	"github.com/hxuan190/guppy_rpc/utils"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const MOVE_PACKAGE_SVC = "move_package_svc"

type MovePackageService struct {
	commonCtx.DefaultService
	pb.UnimplementedMovePackageServiceServer

	dealerSvc *DealerService
}

func (svc *MovePackageService) Id() string {
	return MOVE_PACKAGE_SVC
}

func (svc *MovePackageService) Configure(ctx *commonCtx.Context) error {
	return svc.DefaultService.Configure(ctx)
}

func (svc *MovePackageService) Start() error {
	svc.dealerSvc = svc.Service(DEALER_SVC).(*DealerService)
	log.Info().Msg("MovePackageService started")
	return nil
}

func (svc *MovePackageService) Shutdown() {
	log.Info().Msg("MovePackageService shutting down")
}

func (svc *MovePackageService) GetPackage(ctx context.Context, req *pb.GetPackageRequest) (*pb.GetPackageResponse, error) {
	if req.PackageId == nil || *req.PackageId == "" {
		return nil, status.Error(codes.InvalidArgument, "package_id is required")
	}

	packageID := *req.PackageId

	if _, err := utils.ExtractHexPrefix(packageID); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid package_id format")
	}

	dealerReq := &dto.DealerRequest{
		ID:     fmt.Sprintf("get_package_%s", packageID),
		Method: "sui_getObject",
		Params: []string{packageID},
	}

	dealerResp, err := svc.dealerSvc.RouteRequest(ctx, dealerReq)
	if err != nil {
		log.Error().Err(err).Str("package_id", packageID).Msg("Failed to get package")
		return nil, status.Error(codes.Internal, "failed to query package")
	}

	if dealerResp.Error != nil {
		return nil, status.Error(codes.NotFound, dealerResp.Error.Message)
	}

	pkg, err := svc.parsePackageFromObject(dealerResp.Result)
	if err != nil {
		log.Error().Err(err).Str("package_id", packageID).Msg("Failed to parse package")
		return nil, status.Error(codes.Internal, "failed to parse package")
	}

	return &pb.GetPackageResponse{
		Package: pkg,
	}, nil
}

func (svc *MovePackageService) GetDatatype(ctx context.Context, req *pb.GetDatatypeRequest) (*pb.GetDatatypeResponse, error) {
	if req.PackageId == nil || *req.PackageId == "" {
		return nil, status.Error(codes.InvalidArgument, "package_id is required")
	}
	if req.ModuleName == nil || *req.ModuleName == "" {
		return nil, status.Error(codes.InvalidArgument, "module_name is required")
	}
	if req.Name == nil || *req.Name == "" {
		return nil, status.Error(codes.InvalidArgument, "name is required")
	}

	packageID := *req.PackageId
	moduleName := *req.ModuleName
	datatypeName := *req.Name

	pkgResp, err := svc.GetPackage(ctx, &pb.GetPackageRequest{
		PackageId: &packageID,
	})
	if err != nil {
		return nil, err
	}

	if pkgResp.Package == nil {
		return nil, status.Error(codes.NotFound, "package not found")
	}

	for _, module := range pkgResp.Package.Modules {
		if module.Name != nil && *module.Name == moduleName {
			for _, datatype := range module.Datatypes {
				if datatype.Name != nil && *datatype.Name == datatypeName {
					return &pb.GetDatatypeResponse{
						Datatype: datatype,
					}, nil
				}
			}
		}
	}

	return nil, status.Errorf(codes.NotFound, "datatype %s::%s not found", moduleName, datatypeName)
}

func (svc *MovePackageService) GetFunction(ctx context.Context, req *pb.GetFunctionRequest) (*pb.GetFunctionResponse, error) {
	if req.PackageId == nil || *req.PackageId == "" {
		return nil, status.Error(codes.InvalidArgument, "package_id is required")
	}
	if req.ModuleName == nil || *req.ModuleName == "" {
		return nil, status.Error(codes.InvalidArgument, "module_name is required")
	}
	if req.Name == nil || *req.Name == "" {
		return nil, status.Error(codes.InvalidArgument, "name is required")
	}

	packageID := *req.PackageId
	moduleName := *req.ModuleName
	functionName := *req.Name

	pkgResp, err := svc.GetPackage(ctx, &pb.GetPackageRequest{
		PackageId: &packageID,
	})
	if err != nil {
		return nil, err
	}

	if pkgResp.Package == nil {
		return nil, status.Error(codes.NotFound, "package not found")
	}

	for _, module := range pkgResp.Package.Modules {
		if module.Name != nil && *module.Name == moduleName {
			for _, function := range module.Functions {
				if function.Name != nil && *function.Name == functionName {
					return &pb.GetFunctionResponse{
						Function: function,
					}, nil
				}
			}
		}
	}

	return nil, status.Errorf(codes.NotFound, "function %s::%s not found", moduleName, functionName)
}

func (svc *MovePackageService) ListPackageVersions(ctx context.Context, req *pb.ListPackageVersionsRequest) (*pb.ListPackageVersionsResponse, error) {
	if req.PackageId == nil || *req.PackageId == "" {
		return nil, status.Error(codes.InvalidArgument, "package_id is required")
	}

	packageID := *req.PackageId

	pkgResp, err := svc.GetPackage(ctx, &pb.GetPackageRequest{
		PackageId: &packageID,
	})
	if err != nil {
		return nil, err
	}

	if pkgResp.Package == nil {
		return nil, status.Error(codes.NotFound, "package not found")
	}

	pkg := pkgResp.Package

	versions := []*pb.PackageVersion{}

	if pkg.StorageId != nil && pkg.Version != nil {
		versions = append(versions, &pb.PackageVersion{
			PackageId: pkg.StorageId,
			Version:   pkg.Version,
		})
	}

	if len(pkg.Linkage) > 0 {
		for _, link := range pkg.Linkage {
			if link.UpgradedId != nil && link.UpgradedVersion != nil {
				versions = append(versions, &pb.PackageVersion{
					PackageId: link.UpgradedId,
					Version:   link.UpgradedVersion,
				})
			}
		}
	}

	pageSize := uint32(1000)
	if req.PageSize != nil && *req.PageSize > 0 {
		pageSize = *req.PageSize
		if pageSize > 10000 {
			pageSize = 10000
		}
	}

	startIdx := 0
	if len(req.PageToken) > 0 {
		startIdx = int(req.PageToken[0])
	}

	endIdx := startIdx + int(pageSize)
	if endIdx > len(versions) {
		endIdx = len(versions)
	}

	pagedVersions := versions[startIdx:endIdx]

	var nextPageToken []byte
	if endIdx < len(versions) {
		nextPageToken = []byte{byte(endIdx)}
	}

	return &pb.ListPackageVersionsResponse{
		Versions:      pagedVersions,
		NextPageToken: nextPageToken,
	}, nil
}

func (svc *MovePackageService) parsePackageFromObject(result interface{}) (*pb.Package, error) {
	objMap, ok := result.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid response format")
	}

	dataMap, ok := objMap["data"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("missing data field")
	}

	contentMap, ok := dataMap["content"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("missing content field")
	}

	dataTypeStr, ok := contentMap["dataType"].(string)
	if !ok || dataTypeStr != "package" {
		return nil, fmt.Errorf("object is not a package")
	}

	pkg := &pb.Package{}

	if objectID, ok := dataMap["objectId"].(string); ok {
		pkg.StorageId = &objectID
		pkg.OriginalId = &objectID
	}

	if version, ok := dataMap["version"].(float64); ok {
		ver := uint64(version)
		pkg.Version = &ver
	}

	if disassembled, ok := contentMap["disassembled"].(map[string]interface{}); ok {
		modules := make([]*pb.Module, 0, len(disassembled))
		for moduleName, moduleData := range disassembled {
			module := svc.parseModule(moduleName, moduleData)
			if module != nil {
				modules = append(modules, module)
			}
		}
		pkg.Modules = modules
	}

	if linkageMap, ok := contentMap["linkage"].(map[string]interface{}); ok {
		linkages := make([]*pb.Linkage, 0, len(linkageMap))
		for originalID, upgradedIDVal := range linkageMap {
			if upgradedID, ok := upgradedIDVal.(string); ok {
				oid := originalID
				uid := upgradedID
				linkages = append(linkages, &pb.Linkage{
					OriginalId: &oid,
					UpgradedId: &uid,
				})
			}
		}
		pkg.Linkage = linkages
	}

	return pkg, nil
}

func (svc *MovePackageService) parseModule(name string, data interface{}) *pb.Module {
	moduleName := name
	module := &pb.Module{
		Name:      &moduleName,
		Datatypes: []*pb.DatatypeDescriptor{},
		Functions: []*pb.FunctionDescriptor{},
	}

	moduleStr, ok := data.(string)
	if !ok {
		return module
	}

	bytecode, err := base64.StdEncoding.DecodeString(moduleStr)
	if err == nil {
		module.Contents = bytecode
	}

	return module
}
