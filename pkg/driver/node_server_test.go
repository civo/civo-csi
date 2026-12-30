package driver_test

import (
	"context"
	"os"
	"path"
	"testing"

	"github.com/civo/civo-csi/pkg/driver"
	"github.com/civo/civogo"
	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestNodeStageVolume(t *testing.T) {
	t.Run("Format and mount the volume to a global mount path", func(t *testing.T) {
		fc, _ := civogo.NewFakeClient()
		d, _ := driver.NewTestDriver(fc)

		_, err := d.NodeStageVolume(context.Background(), &csi.NodeStageVolumeRequest{
			VolumeId:          "volume-1",
			StagingTargetPath: "/mnt/my-target",
			VolumeCapability: &csi.VolumeCapability{
				AccessType: &csi.VolumeCapability_Mount{},
				AccessMode: &csi.VolumeCapability_AccessMode{
					Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
				},
			},
		})
		assert.Nil(t, err)

		formatted, _ := d.DiskHotPlugger.IsFormatted("")
		assert.True(t, formatted)

		mounted, _ := d.DiskHotPlugger.IsMounted("/mnt/my-target")
		assert.True(t, mounted)
	})

	t.Run("Does not format the volume if already formatted", func(t *testing.T) {
		fc, _ := civogo.NewFakeClient()
		d, _ := driver.NewTestDriver(fc)

		hotPlugger := &driver.FakeDiskHotPlugger{
			Formatted: true,
		}
		d.DiskHotPlugger = hotPlugger

		_, err := d.NodeStageVolume(context.Background(), &csi.NodeStageVolumeRequest{
			VolumeId:          "volume-1",
			StagingTargetPath: "/mnt/my-target",
			VolumeCapability: &csi.VolumeCapability{
				AccessType: &csi.VolumeCapability_Mount{},
				AccessMode: &csi.VolumeCapability_AccessMode{
					Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
				},
			},
		})
		assert.Nil(t, err)

		formatCalled := hotPlugger.FormatCalled
		assert.False(t, formatCalled)
	})

	t.Run("Returns Not Found gRPC error if the disk isn't plugged in", func(t *testing.T) {
		fc, _ := civogo.NewFakeClient()
		d, _ := driver.NewTestDriver(fc)

		hotPlugger := &driver.FakeDiskHotPlugger{
			DiskAttachmentMissing: true,
		}
		d.DiskHotPlugger = hotPlugger

		_, err := d.NodeStageVolume(context.Background(), &csi.NodeStageVolumeRequest{
			VolumeId:          "volume-1",
			StagingTargetPath: "/mnt/my-target",
			VolumeCapability: &csi.VolumeCapability{
				AccessType: &csi.VolumeCapability_Mount{},
				AccessMode: &csi.VolumeCapability_AccessMode{
					Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
				},
			},
		})

		assert.Equal(t, status.Code(err), codes.NotFound)
	})
}

func TestNodeUnstageVolume(t *testing.T) {
	t.Run("Unmounts the volume from the staging target path", func(t *testing.T) {
		fc, _ := civogo.NewFakeClient()
		d, _ := driver.NewTestDriver(fc)

		// Represents a volume already staged (mounted) at the staging target path
		hotPlugger := &driver.FakeDiskHotPlugger{
			Formatted:  true,
			Mounted:    true,
			Mountpoint: "/mnt/my-target",
		}
		d.DiskHotPlugger = hotPlugger

		_, err := d.NodeUnstageVolume(context.Background(), &csi.NodeUnstageVolumeRequest{
			VolumeId:          "volume-1",
			StagingTargetPath: "/mnt/my-target",
		})
		assert.Nil(t, err)

		assert.False(t, hotPlugger.Mounted)
		mounted, _ := d.DiskHotPlugger.IsMounted("/mnt/my-target")
		assert.False(t, mounted)
	})
}

func TestNodePublishVolume(t *testing.T) {
	t.Run("Bind-mount the volume from the general mount point in to the container", func(t *testing.T) {
		d, _ := driver.NewTestDriver(nil)

		hotPlugger := &driver.FakeDiskHotPlugger{}
		d.DiskHotPlugger = hotPlugger

		targetPath := path.Join(t.TempDir(), "some-path")

		_, err := d.NodePublishVolume(context.Background(), &csi.NodePublishVolumeRequest{
			VolumeId:          "volume-1",
			StagingTargetPath: "/mnt/my-target",
			TargetPath:        targetPath,
			VolumeCapability: &csi.VolumeCapability{
				AccessType: &csi.VolumeCapability_Mount{},
				AccessMode: &csi.VolumeCapability_AccessMode{
					Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
				},
			},
		})
		assert.Nil(t, err)

		mounted, _ := d.DiskHotPlugger.IsMounted(targetPath)
		assert.True(t, mounted)
	})
}

func TestNodeUnpublishVolume(t *testing.T) {
	t.Run("Unmount the bind-mount volume", func(t *testing.T) {
		fc, _ := civogo.NewFakeClient()
		d, _ := driver.NewTestDriver(fc)

		hotPlugger := &driver.FakeDiskHotPlugger{
			Formatted: true,
			Mounted:   true,
		}
		d.DiskHotPlugger = hotPlugger

		targetPath := path.Join(t.TempDir(), "some-path")

		_, err := d.NodeUnpublishVolume(context.Background(), &csi.NodeUnpublishVolumeRequest{
			VolumeId:   "volume-1",
			TargetPath: targetPath,
		})
		assert.Nil(t, err)

		mounted, _ := d.DiskHotPlugger.IsMounted(targetPath)
		assert.False(t, mounted)
	})
}

func TestNodeGetInfo(t *testing.T) {
	t.Run("Find out the instance ID", func(t *testing.T) {
		fc, _ := civogo.NewFakeClient()
		d, _ := driver.NewTestDriver(fc)

		os.Setenv("NODE_ID", "instance-1")
		os.Setenv("REGION", "TESTING")

		resp, err := d.NodeGetInfo(context.Background(), &csi.NodeGetInfoRequest{})
		assert.Nil(t, err)

		assert.Equal(t, "instance-1", resp.NodeId)
		assert.Equal(t, driver.MaxVolumesPerNode, resp.MaxVolumesPerNode)
		assert.Equal(t, "TESTING", resp.AccessibleTopology.Segments["region"])
	})
}

func TestNodeGetVolumeStats(t *testing.T) {
	t.Run("Format and mount the volume to a global mount path", func(t *testing.T) {
		fc, _ := civogo.NewFakeClient()
		d, _ := driver.NewTestDriver(fc)

		hotPlugger := &driver.FakeDiskHotPlugger{
			Formatted:  true,
			Mounted:    true,
			Mountpoint: "/mnt/volume-1",
		}
		d.DiskHotPlugger = hotPlugger

		stats, err := d.DiskHotPlugger.GetStatistics(hotPlugger.Mountpoint)
		assert.Nil(t, err)

		assert.Equal(t, stats.AvailableBytes, int64(3221225472))
		assert.Equal(t, stats.TotalBytes, int64(10737418240))
		assert.Equal(t, stats.UsedBytes, int64(7516192768))
		assert.Equal(t, stats.AvailableInodes, int64(3000))
		assert.Equal(t, stats.TotalInodes, int64(10000))
		assert.Equal(t, stats.UsedInodes, int64(7000))
	})
}

func TestRawBlockVolumes(t *testing.T) {
	t.Run("Stage neither formats nor mounts a raw block volume", func(t *testing.T) {
		d, _ := driver.NewTestDriver(nil)
		hotPlugger := &driver.FakeDiskHotPlugger{}
		d.DiskHotPlugger = hotPlugger

		_, err := d.NodeStageVolume(context.Background(), &csi.NodeStageVolumeRequest{
			VolumeId:          "volume-1",
			StagingTargetPath: "/mnt/my-target",
			VolumeCapability: &csi.VolumeCapability{
				AccessType: &csi.VolumeCapability_Block{Block: &csi.VolumeCapability_BlockVolume{}},
				AccessMode: &csi.VolumeCapability_AccessMode{
					Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
				},
			},
		})
		assert.Nil(t, err)
		assert.False(t, hotPlugger.FormatCalled, "a raw block volume must never be formatted")
		assert.False(t, hotPlugger.MountCalled, "a raw block volume is not mounted at staging")
	})

	t.Run("Stage returns Not Found if the disk isn't plugged in", func(t *testing.T) {
		d, _ := driver.NewTestDriver(nil)
		d.DiskHotPlugger = &driver.FakeDiskHotPlugger{DiskAttachmentMissing: true}

		_, err := d.NodeStageVolume(context.Background(), &csi.NodeStageVolumeRequest{
			VolumeId:          "volume-1",
			StagingTargetPath: "/mnt/my-target",
			VolumeCapability: &csi.VolumeCapability{
				AccessType: &csi.VolumeCapability_Block{Block: &csi.VolumeCapability_BlockVolume{}},
				AccessMode: &csi.VolumeCapability_AccessMode{
					Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
				},
			},
		})
		assert.Equal(t, codes.NotFound, status.Code(err))
	})

	t.Run("Publish bind-mounts the device itself onto the target file", func(t *testing.T) {
		d, _ := driver.NewTestDriver(nil)
		hotPlugger := &driver.FakeDiskHotPlugger{}
		d.DiskHotPlugger = hotPlugger
		targetPath := path.Join(t.TempDir(), "dev", "volume-1")

		_, err := d.NodePublishVolume(context.Background(), &csi.NodePublishVolumeRequest{
			VolumeId:          "volume-1",
			StagingTargetPath: "/mnt/my-target",
			TargetPath:        targetPath,
			Readonly:          true,
			VolumeCapability: &csi.VolumeCapability{
				AccessType: &csi.VolumeCapability_Block{Block: &csi.VolumeCapability_BlockVolume{}},
				AccessMode: &csi.VolumeCapability_AccessMode{
					Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
				},
			},
		})
		assert.Nil(t, err)
		assert.Equal(t, "/fake-dev/disk/by-id/volume-1", hotPlugger.Device, "the device, not the staging path, is bind-mounted")
		assert.Equal(t, targetPath, hotPlugger.Mountpoint)
		assert.Equal(t, "", hotPlugger.MountFilesystem, "empty filesystem type means bind-mount onto a file")
		assert.Equal(t, []string{"bind", "ro"}, hotPlugger.MountFlags)
		_, statErr := os.Stat(targetPath)
		assert.True(t, os.IsNotExist(statErr), "publish must not create a directory at the target path")
	})

	t.Run("Publish is idempotent", func(t *testing.T) {
		d, _ := driver.NewTestDriver(nil)
		targetPath := path.Join(t.TempDir(), "volume-1")
		hotPlugger := &driver.FakeDiskHotPlugger{Mounted: true, Mountpoint: targetPath}
		d.DiskHotPlugger = hotPlugger

		_, err := d.NodePublishVolume(context.Background(), &csi.NodePublishVolumeRequest{
			VolumeId:          "volume-1",
			StagingTargetPath: "/mnt/my-target",
			TargetPath:        targetPath,
			VolumeCapability: &csi.VolumeCapability{
				AccessType: &csi.VolumeCapability_Block{Block: &csi.VolumeCapability_BlockVolume{}},
				AccessMode: &csi.VolumeCapability_AccessMode{
					Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
				},
			},
		})
		assert.Nil(t, err)
		assert.False(t, hotPlugger.MountCalled)
	})

	t.Run("Expand does not resize a filesystem on a raw block volume", func(t *testing.T) {
		fc, _ := civogo.NewFakeClient()
		d, _ := driver.NewTestDriver(fc)
		volume, _ := fc.NewVolume(&civogo.VolumeConfig{Name: "foo", SizeGigabytes: 10})
		hotPlugger := &driver.FakeDiskHotPlugger{}
		d.DiskHotPlugger = hotPlugger

		_, err := d.NodeExpandVolume(context.Background(), &csi.NodeExpandVolumeRequest{
			VolumeId:   volume.ID,
			VolumePath: "/dev/block/volume",
			VolumeCapability: &csi.VolumeCapability{
				AccessType: &csi.VolumeCapability_Block{Block: &csi.VolumeCapability_BlockVolume{}},
				AccessMode: &csi.VolumeCapability_AccessMode{
					Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
				},
			},
		})
		assert.Nil(t, err)
		assert.False(t, hotPlugger.ExpandCalled)
	})

	t.Run("Stats report the device size for a raw block volume", func(t *testing.T) {
		d, _ := driver.NewTestDriver(nil)
		d.DiskHotPlugger = &driver.FakeDiskHotPlugger{
			Mounted: true, Mountpoint: "/var/lib/kubelet/pods/x/volumeDevices/volume-1",
			BlockDevice: true, BlockSize: 20 * driver.BytesInGigabyte,
		}

		resp, err := d.NodeGetVolumeStats(context.Background(), &csi.NodeGetVolumeStatsRequest{
			VolumeId:   "volume-1",
			VolumePath: "/var/lib/kubelet/pods/x/volumeDevices/volume-1",
		})
		assert.Nil(t, err)
		assert.Len(t, resp.Usage, 1)
		assert.Equal(t, int64(20*driver.BytesInGigabyte), resp.Usage[0].Total)
		assert.Equal(t, csi.VolumeUsage_BYTES, resp.Usage[0].Unit)
	})

	t.Run("Filesystem volumes still format, mount and bind-mount the staging path", func(t *testing.T) {
		d, _ := driver.NewTestDriver(nil)
		hotPlugger := &driver.FakeDiskHotPlugger{}
		d.DiskHotPlugger = hotPlugger
		targetPath := path.Join(t.TempDir(), "some-path")

		_, err := d.NodePublishVolume(context.Background(), &csi.NodePublishVolumeRequest{
			VolumeId:          "volume-1",
			StagingTargetPath: "/mnt/my-target",
			TargetPath:        targetPath,
			VolumeCapability: &csi.VolumeCapability{
				AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{}},
				AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER},
			},
		})
		assert.Nil(t, err)
		assert.Equal(t, "/mnt/my-target", hotPlugger.Device)
		assert.Equal(t, "ext4", hotPlugger.MountFilesystem)
	})
}
