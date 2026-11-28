package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	uuid "github.com/satori/go.uuid"
	"github.com/webtor-io/web-ui/models"
	"github.com/webtor-io/web-ui/services/auth"
	vaultModels "github.com/webtor-io/web-ui/models/vault"
)

// --- Mock implementations ---

type mockReaperStore struct {
	expiredResources    []vaultModels.Resource
	expiredResourcesErr error
	pledgesWithUsers    map[string][]vaultModels.Pledge
	pledgesWithUsersErr map[string]error
	ghostResources      []vaultModels.Resource
	ghostResourcesErr   error
	userVPs             []vaultModels.UserVP
	userVPsErr          error
}

func (m *mockReaperStore) GetUserVPsWithFundedPledges(_ context.Context) ([]vaultModels.UserVP, error) {
	return m.userVPs, m.userVPsErr
}

func (m *mockReaperStore) GetExpiredResources(_ context.Context, _ time.Duration, _ time.Duration, _ time.Duration) ([]vaultModels.Resource, error) {
	return m.expiredResources, m.expiredResourcesErr
}

func (m *mockReaperStore) GetGhostResources(_ context.Context) ([]vaultModels.Resource, error) {
	return m.ghostResources, m.ghostResourcesErr
}

func (m *mockReaperStore) GetResourcePledgesWithUsers(_ context.Context, resourceID string) ([]vaultModels.Pledge, error) {
	if m.pledgesWithUsersErr != nil {
		if err, ok := m.pledgesWithUsersErr[resourceID]; ok {
			return nil, err
		}
	}
	if m.pledgesWithUsers != nil {
		return m.pledgesWithUsers[resourceID], nil
	}
	return nil, nil
}

type removePledgeCall struct {
	pledgeID   uuid.UUID
	resourceID string
}

type mockReaperVault struct {
	removePledgeErr    error
	removePledgeCalls  []removePledgeCall
	removeResourceErr  error
	removeResourceIDs  []string
	removePledgeErrMap map[uuid.UUID]error
	updateUserVPIDs    []uuid.UUID
	updateUserVPErr    error
}

func (m *mockReaperVault) UpdateUserVP(_ context.Context, user *auth.User) (*vaultModels.UserVP, error) {
	m.updateUserVPIDs = append(m.updateUserVPIDs, user.ID)
	return &vaultModels.UserVP{UserID: user.ID}, m.updateUserVPErr
}

func (m *mockReaperVault) RemovePledge(_ context.Context, pledge *vaultModels.Pledge) error {
	m.removePledgeCalls = append(m.removePledgeCalls, removePledgeCall{
		pledgeID:   pledge.PledgeID,
		resourceID: pledge.ResourceID,
	})
	if m.removePledgeErrMap != nil {
		if err, ok := m.removePledgeErrMap[pledge.PledgeID]; ok {
			return err
		}
	}
	return m.removePledgeErr
}

func (m *mockReaperVault) RemoveResource(_ context.Context, resourceID string) error {
	m.removeResourceIDs = append(m.removeResourceIDs, resourceID)
	return m.removeResourceErr
}

// --- Test helpers ---

func newTestReaper(store reaperStore, v reaperVault) *reaper {
	return &reaper{
		store:                 store,
		vault:                 v,
		expirePeriod:          7 * 24 * time.Hour,
		abandonedExpirePeriod: 24 * time.Hour,
		transferTimeoutPeriod: 7 * 24 * time.Hour,
	}
}

func makeResource(id string, expiredAt *time.Time) vaultModels.Resource {
	return vaultModels.Resource{
		ResourceID: id,
		RequiredVP: 1.0,
		FundedVP:   1.0,
		Name:       "Test Resource " + id,
		ExpiredAt:  expiredAt,
	}
}

func makePledge(pledgeID uuid.UUID, resourceID string, userID uuid.UUID, amount float64, user *models.User) vaultModels.Pledge {
	return vaultModels.Pledge{
		PledgeID:   pledgeID,
		ResourceID: resourceID,
		UserID:     userID,
		Amount:     amount,
		Funded:     true,
		FrozenAt:   time.Now(),
		User:       user,
	}
}

func timePtr(t time.Time) *time.Time {
	return &t
}

// --- Tests for run ---

func TestRun_NoExpiredResources(t *testing.T) {
	store := &mockReaperStore{expiredResources: []vaultModels.Resource{}}
	v := &mockReaperVault{}
	r := newTestReaper(store, v)

	r.run(context.Background())

	if len(v.removeResourceIDs) != 0 {
		t.Errorf("expected no resources removed, got %d", len(v.removeResourceIDs))
	}
}

func TestRun_GetExpiredResourcesError(t *testing.T) {
	store := &mockReaperStore{expiredResourcesErr: fmt.Errorf("db error")}
	v := &mockReaperVault{}
	r := newTestReaper(store, v)

	r.run(context.Background())

	if len(v.removeResourceIDs) != 0 {
		t.Errorf("expected no resources removed on error, got %d", len(v.removeResourceIDs))
	}
}

func TestRun_MultipleResources(t *testing.T) {
	expired := timePtr(time.Now().Add(-8 * 24 * time.Hour))
	store := &mockReaperStore{
		expiredResources: []vaultModels.Resource{
			makeResource("res1", expired),
			makeResource("res2", expired),
		},
		pledgesWithUsers: map[string][]vaultModels.Pledge{},
	}
	v := &mockReaperVault{}
	r := newTestReaper(store, v)

	r.run(context.Background())

	if len(v.removeResourceIDs) != 2 {
		t.Errorf("expected 2 resources removed, got %d", len(v.removeResourceIDs))
	}
}

// --- Tests for processResource ---

func TestProcessResource_Expired(t *testing.T) {
	expired := timePtr(time.Now().Add(-8 * 24 * time.Hour))
	resource := makeResource("res1", expired)
	userID := uuid.NewV4()
	pledgeID := uuid.NewV4()

	store := &mockReaperStore{
		pledgesWithUsers: map[string][]vaultModels.Pledge{
			"res1": {
				makePledge(pledgeID, "res1", userID, 1.0, &models.User{
					UserID: userID,
					Email:  "user@example.com",
				}),
			},
		},
	}
	v := &mockReaperVault{}
	r := newTestReaper(store, v)

	r.processResource(context.Background(), resource)

	// Should remove pledge
	if len(v.removePledgeCalls) != 1 {
		t.Fatalf("expected 1 pledge removed, got %d", len(v.removePledgeCalls))
	}
	if v.removePledgeCalls[0].pledgeID != pledgeID {
		t.Errorf("expected pledge ID %s, got %s", pledgeID, v.removePledgeCalls[0].pledgeID)
	}

	// Should send expiration notification (not transfer timeout)

	// Should remove resource
	if len(v.removeResourceIDs) != 1 {
		t.Fatalf("expected 1 resource removed, got %d", len(v.removeResourceIDs))
	}
	if v.removeResourceIDs[0] != "res1" {
		t.Errorf("expected resource ID 'res1', got %q", v.removeResourceIDs[0])
	}
}

func TestProcessResource_TransferTimeout(t *testing.T) {
	// ExpiredAt == nil indicates transfer timeout
	resource := makeResource("res1", nil)
	userID := uuid.NewV4()
	pledgeID := uuid.NewV4()

	store := &mockReaperStore{
		pledgesWithUsers: map[string][]vaultModels.Pledge{
			"res1": {
				makePledge(pledgeID, "res1", userID, 1.0, &models.User{
					UserID: userID,
					Email:  "user@example.com",
				}),
			},
		},
	}
	v := &mockReaperVault{}
	r := newTestReaper(store, v)

	r.processResource(context.Background(), resource)

	// Should send transfer timeout notification
}

func TestProcessResource_NoPledges(t *testing.T) {
	expired := timePtr(time.Now().Add(-8 * 24 * time.Hour))
	resource := makeResource("res1", expired)

	store := &mockReaperStore{
		pledgesWithUsers: map[string][]vaultModels.Pledge{
			"res1": {},
		},
	}
	v := &mockReaperVault{}
	r := newTestReaper(store, v)

	r.processResource(context.Background(), resource)

	// No pledges to remove
	if len(v.removePledgeCalls) != 0 {
		t.Errorf("expected no pledges removed, got %d", len(v.removePledgeCalls))
	}

	// No notifications

	// Resource should still be removed
	if len(v.removeResourceIDs) != 1 {
		t.Fatalf("expected 1 resource removed, got %d", len(v.removeResourceIDs))
	}
}

func TestProcessResource_GetPledgesError(t *testing.T) {
	expired := timePtr(time.Now().Add(-8 * 24 * time.Hour))
	resource := makeResource("res1", expired)

	store := &mockReaperStore{
		pledgesWithUsersErr: map[string]error{
			"res1": fmt.Errorf("db error"),
		},
	}
	v := &mockReaperVault{}
	r := newTestReaper(store, v)

	r.processResource(context.Background(), resource)

	// Should not remove resource on pledge fetch error
	if len(v.removeResourceIDs) != 0 {
		t.Errorf("expected no resources removed on pledge error, got %d", len(v.removeResourceIDs))
	}
}

func TestProcessResource_RemoveResourceError(t *testing.T) {
	expired := timePtr(time.Now().Add(-8 * 24 * time.Hour))
	resource := makeResource("res1", expired)

	store := &mockReaperStore{
		pledgesWithUsers: map[string][]vaultModels.Pledge{
			"res1": {},
		},
	}
	v := &mockReaperVault{removeResourceErr: fmt.Errorf("api error")}
	r := newTestReaper(store, v)

	r.processResource(context.Background(), resource)

	// Should attempt to remove resource (it fails but is called)
	if len(v.removeResourceIDs) != 1 {
		t.Errorf("expected 1 remove resource call, got %d", len(v.removeResourceIDs))
	}
}

func TestProcessResource_MultiplePledges(t *testing.T) {
	expired := timePtr(time.Now().Add(-8 * 24 * time.Hour))
	resource := makeResource("res1", expired)
	user1ID := uuid.NewV4()
	user2ID := uuid.NewV4()
	pledge1ID := uuid.NewV4()
	pledge2ID := uuid.NewV4()

	store := &mockReaperStore{
		pledgesWithUsers: map[string][]vaultModels.Pledge{
			"res1": {
				makePledge(pledge1ID, "res1", user1ID, 0.5, &models.User{
					UserID: user1ID,
					Email:  "user1@example.com",
				}),
				makePledge(pledge2ID, "res1", user2ID, 0.5, &models.User{
					UserID: user2ID,
					Email:  "user2@example.com",
				}),
			},
		},
	}
	v := &mockReaperVault{}
	r := newTestReaper(store, v)

	r.processResource(context.Background(), resource)

	if len(v.removePledgeCalls) != 2 {
		t.Fatalf("expected 2 pledges removed, got %d", len(v.removePledgeCalls))
	}
}

// --- Tests for removePledgeAndNotify ---

// --- Tests for sendNotification ---

// --- Tests for full reap flow ---

func TestRun_FullFlow_MixedResources(t *testing.T) {
	expired := timePtr(time.Now().Add(-8 * 24 * time.Hour))
	user1ID := uuid.NewV4()
	user2ID := uuid.NewV4()
	pledge1ID := uuid.NewV4()
	pledge2ID := uuid.NewV4()

	store := &mockReaperStore{
		expiredResources: []vaultModels.Resource{
			makeResource("expired-res", expired), // has ExpiredAt -> expiration
			makeResource("timeout-res", nil),     // no ExpiredAt -> transfer timeout
		},
		pledgesWithUsers: map[string][]vaultModels.Pledge{
			"expired-res": {
				makePledge(pledge1ID, "expired-res", user1ID, 1.0, &models.User{
					UserID: user1ID,
					Email:  "user1@example.com",
				}),
			},
			"timeout-res": {
				makePledge(pledge2ID, "timeout-res", user2ID, 2.0, &models.User{
					UserID: user2ID,
					Email:  "user2@example.com",
				}),
			},
		},
	}
	v := &mockReaperVault{}
	r := newTestReaper(store, v)

	r.run(context.Background())

	// Both pledges should be removed
	if len(v.removePledgeCalls) != 2 {
		t.Fatalf("expected 2 pledges removed, got %d", len(v.removePledgeCalls))
	}

	// Both resources should be removed
	if len(v.removeResourceIDs) != 2 {
		t.Fatalf("expected 2 resources removed, got %d", len(v.removeResourceIDs))
	}
}

func TestRun_PartialPledgeRemovalFailure(t *testing.T) {
	expired := timePtr(time.Now().Add(-8 * 24 * time.Hour))
	user1ID := uuid.NewV4()
	user2ID := uuid.NewV4()
	pledge1ID := uuid.NewV4()
	pledge2ID := uuid.NewV4()

	store := &mockReaperStore{
		expiredResources: []vaultModels.Resource{
			makeResource("res1", expired),
		},
		pledgesWithUsers: map[string][]vaultModels.Pledge{
			"res1": {
				makePledge(pledge1ID, "res1", user1ID, 0.5, &models.User{
					UserID: user1ID,
					Email:  "user1@example.com",
				}),
				makePledge(pledge2ID, "res1", user2ID, 0.5, &models.User{
					UserID: user2ID,
					Email:  "user2@example.com",
				}),
			},
		},
	}
	v := &mockReaperVault{
		removePledgeErrMap: map[uuid.UUID]error{
			pledge1ID: fmt.Errorf("remove error for pledge1"),
		},
	}
	r := newTestReaper(store, v)

	r.run(context.Background())

	// Both pledge removals attempted
	if len(v.removePledgeCalls) != 2 {
		t.Fatalf("expected 2 pledge removal attempts, got %d", len(v.removePledgeCalls))
	}

	// Only one notification (pledge2 succeeded, pledge1 failed)

	// Resource should still be removed
	if len(v.removeResourceIDs) != 1 {
		t.Errorf("expected resource to still be removed, got %d removals", len(v.removeResourceIDs))
	}
}

// --- Tests for ghost resource reaping ---

func TestReapGhostResources_NoGhosts(t *testing.T) {
	store := &mockReaperStore{
		expiredResources: []vaultModels.Resource{},
		ghostResources:   []vaultModels.Resource{},
	}
	v := &mockReaperVault{}
	r := newTestReaper(store, v)

	r.run(context.Background())

	if len(v.removeResourceIDs) != 0 {
		t.Errorf("expected no resources removed, got %d", len(v.removeResourceIDs))
	}
}

func TestReapGhostResources_RemovesGhosts(t *testing.T) {
	store := &mockReaperStore{
		expiredResources: []vaultModels.Resource{},
		ghostResources: []vaultModels.Resource{
			{ResourceID: "ghost1", Name: "Ghost Resource 1", FundedVP: 10.0, RequiredVP: 10.0, Funded: true, Vaulted: true},
			{ResourceID: "ghost2", Name: "Ghost Resource 2", FundedVP: 5.0, RequiredVP: 5.0, Funded: true, Vaulted: true},
		},
	}
	v := &mockReaperVault{}
	r := newTestReaper(store, v)

	r.run(context.Background())

	if len(v.removeResourceIDs) != 2 {
		t.Fatalf("expected 2 ghost resources removed, got %d", len(v.removeResourceIDs))
	}
	if v.removeResourceIDs[0] != "ghost1" || v.removeResourceIDs[1] != "ghost2" {
		t.Errorf("expected ghost1 and ghost2 removed, got %v", v.removeResourceIDs)
	}
	// No pledge removals or notifications for ghost resources
	if len(v.removePledgeCalls) != 0 {
		t.Errorf("expected no pledge removals for ghosts, got %d", len(v.removePledgeCalls))
	}
}

func TestReapGhostResources_GetError(t *testing.T) {
	store := &mockReaperStore{
		expiredResources:  []vaultModels.Resource{},
		ghostResourcesErr: fmt.Errorf("db error"),
	}
	v := &mockReaperVault{}
	r := newTestReaper(store, v)

	r.run(context.Background())

	if len(v.removeResourceIDs) != 0 {
		t.Errorf("expected no resources removed on error, got %d", len(v.removeResourceIDs))
	}
}

func TestReapGhostResources_PartialRemoveError(t *testing.T) {
	store := &mockReaperStore{
		expiredResources: []vaultModels.Resource{},
		ghostResources: []vaultModels.Resource{
			{ResourceID: "ghost1", Name: "Ghost 1", FundedVP: 10.0},
			{ResourceID: "ghost2", Name: "Ghost 2", FundedVP: 5.0},
		},
	}
	// RemoveResource always fails
	v := &mockReaperVault{removeResourceErr: fmt.Errorf("api error")}
	r := newTestReaper(store, v)

	r.run(context.Background())

	// Both removals attempted despite errors
	if len(v.removeResourceIDs) != 2 {
		t.Errorf("expected 2 removal attempts, got %d", len(v.removeResourceIDs))
	}
}

func TestReapGhostResources_MixedWithExpired(t *testing.T) {
	expired := timePtr(time.Now().Add(-8 * 24 * time.Hour))
	userID := uuid.NewV4()

	store := &mockReaperStore{
		expiredResources: []vaultModels.Resource{
			makeResource("expired-res", expired),
		},
		pledgesWithUsers: map[string][]vaultModels.Pledge{
			"expired-res": {
				makePledge(uuid.NewV4(), "expired-res", userID, 1.0, &models.User{
					UserID: userID,
					Email:  "user@example.com",
				}),
			},
		},
		ghostResources: []vaultModels.Resource{
			{ResourceID: "ghost1", Name: "Ghost 1", FundedVP: 10.0},
		},
	}
	v := &mockReaperVault{}
	r := newTestReaper(store, v)

	r.run(context.Background())

	// 1 expired + 1 ghost = 2 resources removed
	if len(v.removeResourceIDs) != 2 {
		t.Fatalf("expected 2 resources removed, got %d", len(v.removeResourceIDs))
	}
	if v.removeResourceIDs[0] != "expired-res" {
		t.Errorf("expected expired-res first, got %q", v.removeResourceIDs[0])
	}
	if v.removeResourceIDs[1] != "ghost1" {
		t.Errorf("expected ghost1 second, got %q", v.removeResourceIDs[1])
	}
	// 1 pledge removal (from expired), 1 notification
	if len(v.removePledgeCalls) != 1 {
		t.Errorf("expected 1 pledge removal, got %d", len(v.removePledgeCalls))
	}
}

// fkReaperVault refuses to remove a resource that still has pledges, the way
// pledge_resource_fk (ON DELETE RESTRICT) does.
type fkReaperVault struct {
	mockReaperVault
	pledges map[string]int
}

func (m *fkReaperVault) RemovePledge(ctx context.Context, pledge *vaultModels.Pledge) error {
	m.pledges[pledge.ResourceID]--
	return m.mockReaperVault.RemovePledge(ctx, pledge)
}

func (m *fkReaperVault) RemoveResource(ctx context.Context, resourceID string) error {
	if m.pledges[resourceID] > 0 {
		return fmt.Errorf("violates foreign key constraint pledge_resource_fk")
	}
	return m.mockReaperVault.RemoveResource(ctx, resourceID)
}

// A ghost with an UNFUNDED pledge left on it: the pledger lost their points,
// the pledge row stayed. Removing the resource alone deleted the content from
// the Vault and then failed on the foreign key -- hourly, for three weeks
// (a1ad8f2e, 2026-08-29..09-21), leaving a row that said "vaulted".
func TestReapGhostResources_WithLeftoverPledge(t *testing.T) {
	userID := uuid.NewV4()
	pledgeID := uuid.NewV4()
	store := &mockReaperStore{
		ghostResources: []vaultModels.Resource{makeResource("ghost", nil)},
		pledgesWithUsers: map[string][]vaultModels.Pledge{
			"ghost": {makePledge(pledgeID, "ghost", userID, 25.8, &models.User{UserID: userID, Email: "user@example.com"})},
		},
	}
	v := &fkReaperVault{pledges: map[string]int{"ghost": 1}}
	r := newTestReaper(store, v)

	r.reapGhostResources(context.Background())

	if len(v.removePledgeCalls) != 1 || v.removePledgeCalls[0].pledgeID != pledgeID {
		t.Fatalf("the leftover pledge was not removed: %+v", v.removePledgeCalls)
	}
	if len(v.removeResourceIDs) != 1 || v.removeResourceIDs[0] != "ghost" {
		t.Fatalf("the ghost was not removed: %v", v.removeResourceIDs)
	}
	// The content was stored and lost its funding: "expired", not "we could
	// not store it" -- although ExpiredAt is nil, which is what processResource
	// reads as a transfer timeout.
}

// The case the ghost sweep was written for: the user is gone, the pledges went
// with them.
func TestReapGhostResources_NoPledges(t *testing.T) {
	store := &mockReaperStore{ghostResources: []vaultModels.Resource{makeResource("ghost", nil)}}
	v := &fkReaperVault{pledges: map[string]int{}}
	newTestReaper(store, v).reapGhostResources(context.Background())
	if len(v.removeResourceIDs) != 1 {
		t.Fatalf("removed %v", v.removeResourceIDs)
	}
}

// --- Tests for resyncUserVP ---

type mockReaperClaims struct {
	points map[uuid.UUID]*float64
	errs   map[uuid.UUID]error
}

func (m *mockReaperClaims) Points(user *auth.User) (*float64, error) {
	if err, ok := m.errs[user.ID]; ok {
		return nil, err
	}
	return m.points[user.ID], nil
}

func vpPtr(v float64) *float64 { return &v }

func makeUserVP(total *float64) (uuid.UUID, vaultModels.UserVP) {
	id := uuid.NewV4()
	return id, vaultModels.UserVP{UserID: id, Total: total, User: &models.User{UserID: id, Email: id.String() + "@example.com"}}
}

func newResyncReaper(vps []vaultModels.UserVP, cl *mockReaperClaims, maxDrops int) (*reaper, *mockReaperVault) {
	v := &mockReaperVault{}
	r := newTestReaper(&mockReaperStore{userVPs: vps}, v)
	r.claims = cl
	r.maxVPDrops = maxDrops
	return r, v
}

func TestResyncUserVP_UpdatesOnlyChangedBalances(t *testing.T) {
	lapsed, lapsedVP := makeUserVP(vpPtr(50))
	paying, payingVP := makeUserVP(vpPtr(250))
	upgraded, upgradedVP := makeUserVP(vpPtr(50))
	cl := &mockReaperClaims{points: map[uuid.UUID]*float64{
		lapsed:   vpPtr(0),
		paying:   vpPtr(250),
		upgraded: vpPtr(1000),
	}}
	r, v := newResyncReaper([]vaultModels.UserVP{lapsedVP, payingVP, upgradedVP}, cl, 10)

	r.resyncUserVP(context.Background())

	if len(v.updateUserVPIDs) != 2 || v.updateUserVPIDs[0] != lapsed || v.updateUserVPIDs[1] != upgraded {
		t.Fatalf("expected updates for lapsed and upgraded only, got %v", v.updateUserVPIDs)
	}
}

func TestResyncUserVP_TooManyDropsChangesNothing(t *testing.T) {
	var vps []vaultModels.UserVP
	cl := &mockReaperClaims{points: map[uuid.UUID]*float64{}}
	for i := 0; i < 3; i++ {
		id, vp := makeUserVP(vpPtr(250))
		vps = append(vps, vp)
		cl.points[id] = vpPtr(0)
	}
	r, v := newResyncReaper(vps, cl, 2)

	r.resyncUserVP(context.Background())

	if len(v.updateUserVPIDs) != 0 {
		t.Fatalf("expected no updates over the drop limit, got %d", len(v.updateUserVPIDs))
	}
}

func TestResyncUserVP_DropsAtTheLimitApply(t *testing.T) {
	var vps []vaultModels.UserVP
	cl := &mockReaperClaims{points: map[uuid.UUID]*float64{}}
	for i := 0; i < 2; i++ {
		id, vp := makeUserVP(vpPtr(250))
		vps = append(vps, vp)
		cl.points[id] = vpPtr(0)
	}
	r, v := newResyncReaper(vps, cl, 2)

	r.resyncUserVP(context.Background())

	if len(v.updateUserVPIDs) != 2 {
		t.Fatalf("expected 2 updates at the limit, got %d", len(v.updateUserVPIDs))
	}
}

func TestResyncUserVP_RaisesDoNotCountAsDrops(t *testing.T) {
	var vps []vaultModels.UserVP
	cl := &mockReaperClaims{points: map[uuid.UUID]*float64{}}
	for i := 0; i < 3; i++ {
		id, vp := makeUserVP(vpPtr(50))
		vps = append(vps, vp)
		cl.points[id] = vpPtr(250)
	}
	r, v := newResyncReaper(vps, cl, 0)

	r.resyncUserVP(context.Background())

	if len(v.updateUserVPIDs) != 3 {
		t.Fatalf("expected raises to apply with a zero drop limit, got %d", len(v.updateUserVPIDs))
	}
}

func TestResyncUserVP_UnlimitedToFiniteIsADrop(t *testing.T) {
	id, vp := makeUserVP(nil)
	cl := &mockReaperClaims{points: map[uuid.UUID]*float64{id: vpPtr(1000)}}
	r, v := newResyncReaper([]vaultModels.UserVP{vp}, cl, 0)

	r.resyncUserVP(context.Background())

	if len(v.updateUserVPIDs) != 0 {
		t.Fatalf("expected unlimited -> 1000 to count as a drop, got %d updates", len(v.updateUserVPIDs))
	}
}

func TestResyncUserVP_ClaimsErrorSkipsUser(t *testing.T) {
	failing, failingVP := makeUserVP(vpPtr(250))
	lapsed, lapsedVP := makeUserVP(vpPtr(250))
	cl := &mockReaperClaims{
		points: map[uuid.UUID]*float64{lapsed: vpPtr(0)},
		errs:   map[uuid.UUID]error{failing: fmt.Errorf("claims unavailable")},
	}
	r, v := newResyncReaper([]vaultModels.UserVP{failingVP, lapsedVP}, cl, 10)

	r.resyncUserVP(context.Background())

	if len(v.updateUserVPIDs) != 1 || v.updateUserVPIDs[0] != lapsed {
		t.Fatalf("expected only the lapsed user updated, got %v", v.updateUserVPIDs)
	}
}

func TestRun_ResyncBeforeReap(t *testing.T) {
	id, vp := makeUserVP(vpPtr(250))
	cl := &mockReaperClaims{points: map[uuid.UUID]*float64{id: vpPtr(0)}}
	r, v := newResyncReaper([]vaultModels.UserVP{vp}, cl, 10)

	r.run(context.Background())

	if len(v.updateUserVPIDs) != 1 {
		t.Fatalf("expected run to resync balances, got %d updates", len(v.updateUserVPIDs))
	}
}
