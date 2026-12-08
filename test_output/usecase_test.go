package testoutput

import (
	mocks "testgen/mocks"
	"testing"

	"andromeda.ottopay.id/ottopoint/ottopoint-orm/entity"
	"andromeda.ottopay.id/ottopoint/ottopoint-orm/entity/ottopoint/earning"
	"andromeda.ottopay.id/ottopoint/ottopoint-orm/entity/ottopoint/iam"
	product "andromeda.ottopay.id/ottopoint/ottopoint-orm/entity/ottopoint/product"
	public "andromeda.ottopay.id/ottopoint/ottopoint-orm/entity/ottopoint/public"
	modelShared "andromeda.ottopay.id/ottopoint/ottopoint-shared/model"
	"github.com/lukmanhafidz/testgen/codegen"
	"github.com/lukmanhafidz/testgen/helper"
	"github.com/lukmanhafidz/testgen/model"
	assert "github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

var (
	mockDataViewBulk              modelShared.DataViewBulk
	mockMProductBrand             product.MProductBrand
	mockListUserEligibilityRes    modelShared.ListUserEligibilityRes
	mockAdminDataReq              modelShared.AdminDataReq
	mockDuplicateEarningRequest   modelShared.DuplicateEarningRequest
	mockEarningInstitution        modelShared.EarningInstitution
	mockMEarningRuleType          earning.MEarningRuleType
	mockProductExcludeInstitution modelShared.ProductExcludeInstitution
	mockUserData                  modelShared.UserData
	mockAdminDataRes              modelShared.AdminDataRes
	mockEmailService              modelShared.EmailService
	mockRoleUpdateReq             modelShared.RoleUpdateReq
	mockAddProductV3Request       modelShared.AddProductV3Request
	mockBaseHeader                modelShared.BaseHeader
	mockReqEmailMaker             modelShared.ReqEmailMaker
	mockReqEmailChecker           modelShared.ReqEmailChecker
	mockViewProductV3Response     modelShared.ViewProductV3Response
	mockCreateAuditReq            model.CreateAuditReq
	mockListApprovalFilter        model.ListApprovalFilter
	mockEditEarningRequestV2      modelShared.EditEarningRequestV2
	mockMEarningReward            earning.MEarningReward
	mockUsersEligibilty           public.UsersEligibilty
	mockIdmRole                   iam.IdmRole
	mockCategoryViewRespV3        modelShared.CategoryViewRespV3
	mockAddEarningRequestV2       modelShared.AddEarningRequestV2
	mockApprovalListReq           modelShared.ApprovalListReq
	mockMEarningSku               earning.MEarningSku
	mockLanguangeResp             modelShared.LanguangeResp
	mockApprovalListData          modelShared.ApprovalListData
	mockIdmUser                   iam.IdmUser
	mockMEarningRuleDt            earning.MEarningRuleDt
	mockUpdateStatusApprovalReq   model.UpdateStatusApprovalReq
	mockBaseEntityV3              entity.BaseEntityV3
	mockCategoryAddReqV3          modelShared.CategoryAddReqV3
	mockViewRoleData              modelShared.ViewRoleData
	mockMProduct                  product.MProduct
	mockEarningType               modelShared.EarningType
	mockEditProductV3Request      modelShared.EditProductV3Request
	mockIdmMenu                   iam.IdmMenu
	mockMApproval                 public.MApproval
	mockAddApprovalReq            modelShared.AddApprovalReq
	mockUserDataReq               modelShared.UserDataReq
	mockUserActivation            modelShared.UserActivation
	mockSendEmailReq              model.SendEmailReq
	mockNewBaseResp               modelShared.NewBaseResp
	mockUsers                     public.Users
	mockNewBaseRespPage           modelShared.NewBaseRespPage
	mockViewEarningResponseV2     modelShared.ViewEarningResponseV2
	mockRoleAddReq                modelShared.RoleAddReq
	mockSendDataMenuReq           modelShared.SendDataMenuReq
	mockMEarningEventName         earning.MEarningEventName
	mockProductIncludeInstitution modelShared.ProductIncludeInstitution
	mockUserStatusReq             modelShared.UserStatusReq
	mockViewConfigurationResponse modelShared.ViewConfigurationResponse
	mockMInstitution              public.MInstitution
	mockChild                     modelShared.Child
	mockBaseEntity                entity.BaseEntity
)

type approvalTestRepo2 struct {
	approvalRepo         *mocks.IMApproval
	idmMenuRepo          *mocks.IIdmMenu
	earningRepo          *mocks.IMEarning
	earningRewardRepo    *mocks.IMEarningReward
	institutionRepo      *mocks.IMInstitution
	productRepo          *mocks.IMProduct
	idmUser              *mocks.IIdmUser
	hbulk                *mocks.IHBulk
	mCategory            *mocks.IMCategory
	idmRoleRepo          *mocks.IIdmRole
	auditRepo            *mocks.IMAudit
	usersEligibilityRepo *mocks.IUsersEligibility
	usersRepo            *mocks.IUsers
	mConfigRepo          *mocks.IMConfig
	mLanguageRepo        *mocks.IMLanguage
	mSubjectRepo         *mocks.IMSubject
	mCategoryLang        *mocks.IMCategoryLang
}

func NewApprovalTestRepo2() *approvalTestRepo2 {
	approvalRepo := new(mocks.IMApproval)
	idmMenuRepo := new(mocks.IIdmMenu)
	earningRepo := new(mocks.IMEarning)
	earningRewardRepo := new(mocks.IMEarningReward)
	institutionRepo := new(mocks.IMInstitution)
	productRepo := new(mocks.IMProduct)
	idmUser := new(mocks.IIdmUser)
	hbulk := new(mocks.IHBulk)
	mCategory := new(mocks.IMCategory)
	idmRoleRepo := new(mocks.IIdmRole)
	auditRepo := new(mocks.IMAudit)
	usersEligibilityRepo := new(mocks.IUsersEligibility)
	usersRepo := new(mocks.IUsers)
	mConfigRepo := new(mocks.IMConfig)
	mLanguageRepo := new(mocks.IMLanguage)
	mSubjectRepo := new(mocks.IMSubject)
	mCategoryLang := new(mocks.IMCategoryLang)

	return &approvalTestRepo2{
		approvalRepo:         approvalRepo,
		auditRepo:            auditRepo,
		earningRepo:          earningRepo,
		earningRewardRepo:    earningRewardRepo,
		hbulk:                hbulk,
		idmMenuRepo:          idmMenuRepo,
		idmRoleRepo:          idmRoleRepo,
		idmUser:              idmUser,
		institutionRepo:      institutionRepo,
		mCategory:            mCategory,
		mCategoryLang:        mCategoryLang,
		mConfigRepo:          mConfigRepo,
		mLanguageRepo:        mLanguageRepo,
		mSubjectRepo:         mSubjectRepo,
		productRepo:          productRepo,
		usersEligibilityRepo: usersEligibilityRepo,
		usersRepo:            usersRepo,
	}
}

func TestApprovalUsecase2(t *testing.T) {
	db, _ := helper.GenerateTx(nil)
	approvalTestRepo2Test := NewApprovalTestRepo2()
	approvalTestRepo2 := codegen.NewApprovalUsecase2(db, approvalTestRepo2Test.approvalRepo, approvalTestRepo2Test.idmMenuRepo, approvalTestRepo2Test.earningRepo, approvalTestRepo2Test.earningRewardRepo, approvalTestRepo2Test.institutionRepo, approvalTestRepo2Test.productRepo, approvalTestRepo2Test.idmUser, approvalTestRepo2Test.hbulk, approvalTestRepo2Test.mCategory, approvalTestRepo2Test.idmRoleRepo, approvalTestRepo2Test.auditRepo, approvalTestRepo2Test.usersEligibilityRepo, approvalTestRepo2Test.usersRepo, approvalTestRepo2Test.mConfigRepo, approvalTestRepo2Test.mLanguageRepo, approvalTestRepo2Test.mSubjectRepo, approvalTestRepo2Test.mCategoryLang)

	testUpdateStatusApprovalResult := approvalTestRepo2Test.TestUpdateStatusApproval(t, approvalTestRepo2)
	assert.Equal(t, true, testUpdateStatusApprovalResult)

	testAddApprovalResult := approvalTestRepo2Test.TestAddApproval(t, approvalTestRepo2)
	assert.Equal(t, true, testAddApprovalResult)

	testViewDetailApprovalResult := approvalTestRepo2Test.TestViewDetailApproval(t, approvalTestRepo2)
	assert.Equal(t, true, testViewDetailApprovalResult)

	testListApprovalUseCaseResult := approvalTestRepo2Test.TestListApprovalUseCase(t, approvalTestRepo2)
	assert.Equal(t, true, testListApprovalUseCaseResult)

	testGetDataByMenuResult := approvalTestRepo2Test.TestGetDataByMenu(t, approvalTestRepo2)
	assert.Equal(t, true, testGetDataByMenuResult)

	testValidatePermissionResult := approvalTestRepo2Test.TestValidatePermission(t, approvalTestRepo2)
	assert.Equal(t, true, testValidatePermissionResult)

	testCreateAuditDataResult := approvalTestRepo2Test.TestCreateAuditData(t, approvalTestRepo2)
	assert.Equal(t, true, testCreateAuditDataResult)

}

func MockDBConn(isCommit, isRollback bool) *gorm.DB {
	db, sqlMock := helper.GenerateTx(nil)

	if isCommit {
		sqlMock.ExpectBegin()
		sqlMock.ExpectCommit()
	} else if isRollback {
		sqlMock.ExpectBegin()
		sqlMock.ExpectCommit()
	}

	return db
}

func RunTest(t *testing.T, name string, fn func(t *testing.T)) {
	t.Helper()

	if !t.Run(name, fn) {
		t.FailNow() // stops the parent test immediately
	}
}
