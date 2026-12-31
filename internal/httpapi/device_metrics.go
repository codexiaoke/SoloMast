package httpapi

import (
	"context"

	"solomast/internal/devices"
	"solomast/internal/httpapi/generated"
)

// GetDeviceMetrics shares the device inventory's owner check even when the host is offline.
func (h *apiHandler) GetDeviceMetrics(ctx context.Context, in generated.GetDeviceMetricsRequestObject) (generated.GetDeviceMetricsResponseObject, error) {
	actor, _ := actorFromContext(ctx)
	if err := h.deviceAccess(ctx, actor, in.WorkspaceId); err != nil {
		return nil, err
	}
	data, err := h.devices.Metrics(ctx, devices.Key{Workspace: in.WorkspaceId, ID: in.DeviceId}, string(in.Params.Window))
	if err != nil {
		return nil, err
	}
	out := generated.GetDeviceMetrics200JSONResponse{Start: data.Start.Unix(), End: data.End.Unix(), StepSeconds: data.Step, Points: make([]generated.DeviceMetricPoint, 0, len(data.Points))}
	for _, p := range data.Points {
		out.Points = append(out.Points, generated.DeviceMetricPoint{At: p.At.Unix(), Samples: p.Samples, Gap: p.Gap, Average: metricValues(p.Average), Minimum: metricValues(p.Minimum), Maximum: metricValues(p.Maximum)})
	}
	return out, nil
}

func metricValues(v devices.Reading) generated.DeviceMetricValues {
	return generated.DeviceMetricValues{Cpu: v.CPU, Memory: v.Memory, Disk: v.Disk, Swap: v.Swap, Rx: v.Rx, Tx: v.Tx, Read: v.Read, Write: v.Write, Load1: v.Load1, Load5: v.Load5, Load15: v.Load15}
}
