package testoutput

import (
	"testing"

	"andromeda.ottopay.id/ottopoint/ottopoint-orm/entity"
	"andromeda.ottopay.id/ottopoint/ottopoint-orm/entity/ottopoint/earning"
	"andromeda.ottopay.id/ottopoint/ottopoint-orm/entity/ottopoint/iam"
	product "andromeda.ottopay.id/ottopoint/ottopoint-orm/entity/ottopoint/product"
	public "andromeda.ottopay.id/ottopoint/ottopoint-orm/entity/ottopoint/public"
	modelShared "andromeda.ottopay.id/ottopoint/ottopoint-shared/model"
	"github.com/lukmanhafidz/testgen/codegen"
	"github.com/lukmanhafidz/testgen/model"
)

func (r *approvalTestRepo2) TestUpdateStatusApproval(t *testing.T, usecase codegen.IApprovalUsecase2) bool {
	initNewApprovalUsecase2Data()
	result := true
	return result
}
func (r *approvalTestRepo2) TestAddApproval(t *testing.T, usecase codegen.IApprovalUsecase2) bool {
	initNewApprovalUsecase2Data()
	result := true
	return result
}
func (r *approvalTestRepo2) TestViewDetailApproval(t *testing.T, usecase codegen.IApprovalUsecase2) bool {
	initNewApprovalUsecase2Data()
	result := true
	return result
}
func (r *approvalTestRepo2) TestListApprovalUseCase(t *testing.T, usecase codegen.IApprovalUsecase2) bool {
	initNewApprovalUsecase2Data()
	result := true
	return result
}
func (r *approvalTestRepo2) TestGetDataByMenu(t *testing.T, usecase codegen.IApprovalUsecase2) bool {
	initNewApprovalUsecase2Data()
	result := true
	return result
}
func (r *approvalTestRepo2) TestValidatePermission(t *testing.T, usecase codegen.IApprovalUsecase2) bool {
	initNewApprovalUsecase2Data()
	result := true
	return result
}
func (r *approvalTestRepo2) TestCreateAuditData(t *testing.T, usecase codegen.IApprovalUsecase2) bool {
	initNewApprovalUsecase2Data()
	result := true
	return result
}
func initNewApprovalUsecase2Data() {
	mockMInstitution = public.MInstitution{}
	mockChild = modelShared.Child{}
	mockBaseEntity = entity.BaseEntity{}
	mockDataViewBulk = modelShared.DataViewBulk{}
	mockMProductBrand = product.MProductBrand{}
	mockListUserEligibilityRes = modelShared.ListUserEligibilityRes{}
	mockAdminDataReq = modelShared.AdminDataReq{}
	mockDuplicateEarningRequest = modelShared.DuplicateEarningRequest{}
	mockEarningInstitution = modelShared.EarningInstitution{}
	mockMEarningRuleType = earning.MEarningRuleType{}
	mockProductExcludeInstitution = modelShared.ProductExcludeInstitution{}
	mockUserData = modelShared.UserData{}
	mockAdminDataRes = modelShared.AdminDataRes{}
	mockEmailService = modelShared.EmailService{}
	mockRoleUpdateReq = modelShared.RoleUpdateReq{}
	mockAddProductV3Request = modelShared.AddProductV3Request{}
	mockBaseHeader = modelShared.BaseHeader{}
	mockReqEmailMaker = modelShared.ReqEmailMaker{}
	mockReqEmailChecker = modelShared.ReqEmailChecker{}
	mockViewProductV3Response = modelShared.ViewProductV3Response{}
	mockCreateAuditReq = model.CreateAuditReq{}
	mockListApprovalFilter = model.ListApprovalFilter{}
	mockEditEarningRequestV2 = modelShared.EditEarningRequestV2{}
	mockMEarningReward = earning.MEarningReward{}
	mockUsersEligibilty = public.UsersEligibilty{}
	mockIdmRole = iam.IdmRole{}
	mockCategoryViewRespV3 = modelShared.CategoryViewRespV3{}
	mockAddEarningRequestV2 = modelShared.AddEarningRequestV2{}
	mockApprovalListReq = modelShared.ApprovalListReq{}
	mockMEarningSku = earning.MEarningSku{}
	mockLanguangeResp = modelShared.LanguangeResp{}
	mockApprovalListData = modelShared.ApprovalListData{}
	mockIdmUser = iam.IdmUser{}
	mockMEarningRuleDt = earning.MEarningRuleDt{}
	mockUpdateStatusApprovalReq = model.UpdateStatusApprovalReq{}
	mockBaseEntityV3 = entity.BaseEntityV3{}
	mockCategoryAddReqV3 = modelShared.CategoryAddReqV3{}
	mockViewRoleData = modelShared.ViewRoleData{}
	mockMProduct = product.MProduct{}
	mockEarningType = modelShared.EarningType{}
	mockEditProductV3Request = modelShared.EditProductV3Request{}
	mockIdmMenu = iam.IdmMenu{}
	mockMApproval = public.MApproval{}
	mockAddApprovalReq = modelShared.AddApprovalReq{}
	mockUserDataReq = modelShared.UserDataReq{}
	mockUserActivation = modelShared.UserActivation{}
	mockSendEmailReq = model.SendEmailReq{}
	mockNewBaseResp = modelShared.NewBaseResp{}
	mockUsers = public.Users{}
	mockNewBaseRespPage = modelShared.NewBaseRespPage{}
	mockViewEarningResponseV2 = modelShared.ViewEarningResponseV2{}
	mockRoleAddReq = modelShared.RoleAddReq{}
	mockSendDataMenuReq = modelShared.SendDataMenuReq{}
	mockMEarningEventName = earning.MEarningEventName{}
	mockProductIncludeInstitution = modelShared.ProductIncludeInstitution{}
	mockUserStatusReq = modelShared.UserStatusReq{}
	mockViewConfigurationResponse = modelShared.ViewConfigurationResponse{}
}
