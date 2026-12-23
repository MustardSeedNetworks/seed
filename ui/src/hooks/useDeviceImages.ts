/**
 * Data hooks for device software images (P-D3): the uploaded images, and the
 * two jobs that put one on a device and reload the device onto it.
 */

import { useQuery } from '@tanstack/react-query';
import { api } from '../api/client';
import type { FileUpload } from '../api/upload';
import type {
  DeviceImage,
  DeviceImageList,
  ImagePlatform,
  ImageReloadResult,
  ImageStageResult,
} from '../types/deviceImages';
import type { JobResponse } from '../types/generated/job-response';

const IMAGES = '/api/v1/device-images';

export function useDeviceImages() {
  return useQuery({
    queryKey: ['device-images'],
    queryFn: () => api.get<DeviceImageList>(IMAGES),
  });
}

export interface ImageDetails {
  name: string;
  platform: ImagePlatform;
  /** The vendor's hex SHA-256 or SHA-512; an image that differs is refused. */
  hash: string;
}

export function uploadDeviceImage(details: ImageDetails, upload: FileUpload): Promise<DeviceImage> {
  return api.upload<DeviceImage>(`${IMAGES}?${new URLSearchParams({ ...details })}`, upload);
}

export function deleteDeviceImage(imageId: string): Promise<void> {
  return api.delete<void>(`${IMAGES}/${encodeURIComponent(imageId)}`);
}

export function stageDeviceImage(imageId: string, targetId: string): Promise<JobResponse> {
  return api.post<JobResponse>(`${IMAGES}/${encodeURIComponent(imageId)}/stage`, { targetId });
}

export function reloadOntoImage(imageId: string, targetId: string): Promise<JobResponse> {
  return api.post<JobResponse>(`${IMAGES}/${encodeURIComponent(imageId)}/reload`, { targetId });
}

export function isStageResult(value: unknown): value is ImageStageResult {
  return hasOutcome(value);
}

export function isReloadResult(value: unknown): value is ImageReloadResult {
  return hasOutcome(value);
}

function hasOutcome(value: unknown): boolean {
  return typeof value === 'object' && value !== null && 'outcome' in value;
}
