// Package fs3 —— 3FS 存储管理 HTTP 层：只做参数解析与响应装配。
package fs3

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"gitcode.com/opic-ontology/opic-techbase/internal/api/common"
	"gitcode.com/opic-ontology/opic-techbase/internal/middleware"
	svc "gitcode.com/opic-ontology/opic-techbase/internal/service/fs3"
)

// Register 把 3FS 域接口挂到 /api/v1/fs3。
func Register(v1 *gin.RouterGroup) {
	authed := v1.Group("/fs3", middleware.LoginRequired())
	write := v1.Group("/fs3", middleware.LoginRequired(), middleware.OperationAudit())
	manage := func(h gin.HandlerFunc) []gin.HandlerFunc {
		return []gin.HandlerFunc{middleware.RequirePermission("system:fs3:manage"), h}
	}

	authed.GET("/clusters", ClusterList)
	authed.GET("/clusters/:id", ClusterGet)
	authed.GET("/clusters/:id/overview", ClusterOverview)
	authed.GET("/clusters/:id/nodes", NodeList)
	authed.GET("/clusters/:id/disks", DiskList)
	authed.GET("/clusters/:id/chains", ChainList)
	authed.GET("/clusters/:id/chain-tables", ChainTableList)
	authed.GET("/clusters/:id/targets", TargetList)
	authed.GET("/clusters/:id/pools", PoolList)
	authed.GET("/clusters/:id/metrics", MetricList)
	authed.GET("/clusters/:id/audits", AuditList)
	authed.GET("/clusters/:id/inspections", InspectionList)
	authed.GET("/inspections/:id", InspectionGet)

	write.POST("/clusters", manage(ClusterCreate)...)
	write.PUT("/clusters/:id", manage(ClusterUpdate)...)
	write.DELETE("/clusters/:id", manage(ClusterDelete)...)
	write.POST("/clusters/:id/test", manage(ClusterTest)...)
	write.POST("/clusters/:id/sync", manage(ClusterSync)...)
	write.POST("/clusters/:id/link-k8s/:k8sId", manage(ClusterLinkK8s)...)
	write.POST("/clusters/:id/nodes", manage(NodeCreate)...)
	write.PUT("/clusters/:id/nodes/:nodeId", manage(NodeUpdate)...)
	write.DELETE("/clusters/:id/nodes/:nodeId", manage(NodeDelete)...)
	write.POST("/clusters/:id/nodes/:nodeId/action", manage(NodeAction)...)
	write.POST("/clusters/:id/nodes/:nodeId/lifecycle", manage(NodeLifecycle)...)
	write.POST("/clusters/:id/disks", manage(DiskCreate)...)
	write.PUT("/clusters/:id/disks/:nodeId/:diskIndex", manage(DiskUpdate)...)
	write.DELETE("/clusters/:id/disks/:nodeId/:diskIndex", manage(DiskDelete)...)
	write.POST("/clusters/:id/disks/:nodeId/:diskIndex/targets", manage(DiskTargetCreate)...)
	write.POST("/clusters/:id/disks/:nodeId/:diskIndex/lifecycle", manage(DiskLifecycle)...)
	write.POST("/clusters/:id/targets/:targetId/action", manage(TargetAction)...)
	write.POST("/clusters/:id/pools", manage(PoolCreate)...)
	write.PUT("/pools/:id", manage(PoolUpdate)...)
	write.DELETE("/pools/:id", manage(PoolDelete)...)
	write.POST("/pools/:id/destroy", manage(PoolDestroy)...)
	write.POST("/clusters/:id/inspections", manage(InspectionRun)...)

	authed.GET("/k8s-clusters", K8sClusterList)
	authed.POST("/k8s-clusters/:id/detect", K8sClusterDetect)
	write.POST("/k8s-clusters/:id/onboard", manage(K8sClusterOnboard)...)
	authed.POST("/k8s-clusters/:id/install-plan", K8sClusterInstallPlan)
	write.POST("/k8s-clusters/:id/install", manage(K8sClusterInstall)...)
	authed.GET("/install-jobs", InstallJobList)
	authed.GET("/install-jobs/:id", InstallJobGet)
}

func ClusterList(c *gin.Context) {
	page, size := common.PageOf(c)
	row, err := svc.ListClusters(page, size, strings.TrimSpace(c.Query("q")))
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func ClusterGet(c *gin.Context) {
	row, err := svc.GetCluster(common.PathID(c, "id"))
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func ClusterCreate(c *gin.Context) {
	row, err := svc.CreateCluster(common.BindJSON(c), common.UserOf(c).Username)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func ClusterUpdate(c *gin.Context) {
	row, err := svc.UpdateCluster(common.PathID(c, "id"), common.BindJSON(c), common.UserOf(c).Username)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func ClusterDelete(c *gin.Context) {
	if err := svc.DeleteCluster(common.PathID(c, "id")); err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, nil, "")
}

func ClusterTest(c *gin.Context) {
	row, err := svc.TestCluster(common.PathID(c, "id"))
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func ClusterSync(c *gin.Context) {
	row, err := svc.SyncCluster(common.PathID(c, "id"))
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func ClusterOverview(c *gin.Context) {
	refresh := c.Query("refresh") == "1" || c.Query("refresh") == "true"
	row, err := svc.Overview(common.PathID(c, "id"), refresh)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func NodeList(c *gin.Context) {
	row, err := svc.ListNodes(common.PathID(c, "id"))
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func NodeCreate(c *gin.Context) {
	row, err := svc.CreateNode(common.PathID(c, "id"), common.BindJSON(c), common.UserOf(c).Username)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func NodeUpdate(c *gin.Context) {
	row, err := svc.UpdateNode(common.PathID(c, "id"), strings.TrimSpace(c.Param("nodeId")), common.BindJSON(c), common.UserOf(c).Username)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func NodeDelete(c *gin.Context) {
	if err := svc.DeleteNode(common.PathID(c, "id"), strings.TrimSpace(c.Param("nodeId")), common.UserOf(c).Username); err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, nil, "")
}

func DiskList(c *gin.Context) {
	row, err := svc.ListDisks(common.PathID(c, "id"))
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func DiskCreate(c *gin.Context) {
	row, err := svc.CreateDisk(common.PathID(c, "id"), common.BindJSON(c), common.UserOf(c).Username)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func DiskUpdate(c *gin.Context) {
	diskIndex, _ := strconv.Atoi(c.Param("diskIndex"))
	row, err := svc.UpdateDisk(common.PathID(c, "id"), strings.TrimSpace(c.Param("nodeId")), diskIndex, common.BindJSON(c), common.UserOf(c).Username)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func DiskDelete(c *gin.Context) {
	diskIndex, _ := strconv.Atoi(c.Param("diskIndex"))
	if err := svc.DeleteDisk(common.PathID(c, "id"), strings.TrimSpace(c.Param("nodeId")), diskIndex, common.UserOf(c).Username); err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, nil, "")
}

func DiskTargetCreate(c *gin.Context) {
	diskIndex, _ := strconv.Atoi(c.Param("diskIndex"))
	row, err := svc.CreateTargetByDisk(common.PathID(c, "id"), strings.TrimSpace(c.Param("nodeId")), diskIndex, common.UserOf(c).Username)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func NodeLifecycle(c *gin.Context) {
	body := common.BindJSON(c)
	action := strings.TrimSpace(fmt.Sprint(body["lifecycle_action"]))
	nodeID := strings.TrimSpace(c.Param("nodeId"))
	clusterID := common.PathID(c, "id")
	var row map[string]any
	var err error
	switch action {
	case "add":
		body["node_id"] = nodeID
		row, err = svc.AddNodeLifecycle(clusterID, body, common.UserOf(c).Username)
	case "remove":
		removeFromK8s := body["remove_from_k8s"] == true || fmt.Sprint(body["remove_from_k8s"]) == "true"
		row, err = svc.RemoveNodeLifecycle(clusterID, nodeID, removeFromK8s,
			common.Trim(body["confirm_node_id"]), common.UserOf(c).Username)
	default:
		row, err = nil, fmt.Errorf("lifecycle_action 必须是 add/remove 之一")
	}
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func DiskLifecycle(c *gin.Context) {
	diskIndex, _ := strconv.Atoi(c.Param("diskIndex"))
	body := common.BindJSON(c)
	body["node_id"] = strings.TrimSpace(c.Param("nodeId"))
	body["disk_index"] = diskIndex
	row, err := svc.AddDiskLifecycle(common.PathID(c, "id"), body, common.UserOf(c).Username)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func PoolDestroy(c *gin.Context) {
	body := common.BindJSON(c)
	row, err := svc.DestroyPoolLifecycle(common.PathID(c, "id"), common.Trim(body["confirm_name"]), common.UserOf(c).Username)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func ChainList(c *gin.Context) {
	row, err := svc.ListChains(common.PathID(c, "id"))
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func ChainTableList(c *gin.Context) {
	row, err := svc.ListChainTables(common.PathID(c, "id"))
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func TargetList(c *gin.Context) {
	page, size := common.PageOf(c)
	row, err := svc.ListTargets(common.PathID(c, "id"), page, size, c.Query("node_id"), c.Query("state"))
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func PoolList(c *gin.Context) {
	page, size := common.PageOf(c)
	row, err := svc.ListPools(common.PathID(c, "id"), page, size)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func PoolCreate(c *gin.Context) {
	row, err := svc.CreatePool(common.PathID(c, "id"), common.BindJSON(c), common.UserOf(c).Username)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func PoolUpdate(c *gin.Context) {
	row, err := svc.UpdatePool(common.PathID(c, "id"), common.BindJSON(c), common.UserOf(c).Username)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func PoolDelete(c *gin.Context) {
	if err := svc.DeletePool(common.PathID(c, "id")); err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, nil, "")
}

func MetricList(c *gin.Context) {
	row, err := svc.ListMetrics(common.PathID(c, "id"), 120)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func AuditList(c *gin.Context) {
	row, err := svc.ListAudit(common.PathID(c, "id"), 100)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func InspectionList(c *gin.Context) {
	page, size := common.PageOf(c)
	row, err := svc.ListInspections(common.PathID(c, "id"), page, size, c.Query("status"))
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func InspectionGet(c *gin.Context) {
	row, err := svc.GetInspection(common.PathID(c, "id"))
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func InspectionRun(c *gin.Context) {
	body := common.BindJSON(c)
	row, err := svc.RunInspection(common.PathID(c, "id"), common.Trim(body["name"]), common.UserOf(c).Username)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func NodeAction(c *gin.Context) {
	body := common.BindJSON(c)
	row, err := svc.NodeAction(common.PathID(c, "id"), c.Param("nodeId"),
		common.Trim(body["action"]), common.Trim(body["payload"]), common.UserOf(c).Username)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func TargetAction(c *gin.Context) {
	body := common.BindJSON(c)
	force := common.Trim(body["force"]) == "true" || common.Trim(body["force"]) == "1"
	row, err := svc.TargetAction(common.PathID(c, "id"), c.Param("targetId"),
		common.Trim(body["action"]), common.UserOf(c).Username, force)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func ClusterLinkK8s(c *gin.Context) {
	row, err := svc.LinkK8sCluster(common.PathID(c, "id"), common.PathID(c, "k8sId"))
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func K8sClusterList(c *gin.Context) {
	page, size := common.PageOf(c)
	row, err := svc.K8sClusterList(page, size, strings.TrimSpace(c.Query("q")))
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func K8sClusterDetect(c *gin.Context) {
	body := common.BindJSON(c)
	row, err := svc.Detect3FS(common.PathID(c, "id"), common.Trim(body["namespace"]))
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func K8sClusterOnboard(c *gin.Context) {
	body := common.BindJSON(c)
	row, err := svc.OnboardFromK8s(common.PathID(c, "id"),
		common.Trim(body["namespace"]), common.Trim(body["admin_pod"]),
		common.Trim(body["mgmtd_address"]), common.UserOf(c).Username)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func K8sClusterInstallPlan(c *gin.Context) {
	row, err := svc.InstallPlan(common.PathID(c, "id"), common.BindJSON(c))
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func K8sClusterInstall(c *gin.Context) {
	row, err := svc.CreateInstallJob(common.PathID(c, "id"), common.BindJSON(c), common.UserOf(c).Username)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func InstallJobList(c *gin.Context) {
	page, size := common.PageOf(c)
	k8sID := int64(0)
	if v := strings.TrimSpace(c.Query("k8s_cluster_id")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			k8sID = n
		}
	}
	row, err := svc.ListInstallJobs(k8sID, page, size)
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}

func InstallJobGet(c *gin.Context) {
	row, err := svc.GetInstallJob(common.PathID(c, "id"))
	if err != nil {
		common.FailJSON(c, err)
		return
	}
	common.OKJSON(c, row, "")
}
