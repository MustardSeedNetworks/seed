/** Device software images (internal/deviceconfig images.go, stage.go, reload.go). */

/** The platforms Seed can stage an image on. */
export type ImagePlatform = 'cisco-ios' | 'arista-eos' | 'juniper-junos';

export interface DeviceImage {
  id: string;
  name: string;
  platform: ImagePlatform;
  size: number;
  sha256: string;
  uploadedBy: string;
  uploadedAt: string;
}

export interface DeviceImageList {
  count: number;
  images: DeviceImage[];
}

/** The staging job's result. */
export interface ImageStageResult {
  outcome: 'boot_set' | 'refused' | 'failed';
  reason?: string;
  runningVersion?: string;
  bootImage?: string;
}

/** The reload job's result. */
export interface ImageReloadResult {
  outcome: 'verified' | 'refused' | 'failed' | 'wrong_image' | 'unreachable';
  reason?: string;
  fromVersion?: string;
  /** What the device came back on. */
  version?: string;
}
