export interface ApiMeta {
  next_cursor?: string;
  has_more: boolean;
  limit?: number;
}

export interface ApiErrorBody {
  code: string;
  message: string;
  details?: unknown;
}

export interface ApiEnvelope<T> {
  success: boolean;
  data: T;
  meta?: ApiMeta;
  error?: ApiErrorBody;
  request_id?: string;
}

export interface UserRecord {
  id: string;
  firebase_uid: string;
  email: string;
  email_verified: boolean;
  display_name: string;
  avatar_url: string;
  auth_provider: string;
  role: string;
  onboarded_at: string | null;
  created_at: string;
  updated_at: string;
}

export interface UserSettings {
  user_id: string;
  ai_analysis_enabled: boolean;
  face_grouping_consent: boolean;
  auto_smart_albums: boolean;
  email_notifications: boolean;
  upload_notifications: boolean;
  theme: "light" | "dark" | "system";
  default_gallery_view: "masonry" | "grid" | "list";
  trash_retention_days: number;
}

export interface StorageUsage {
  user_id: string;
  used_bytes: number;
  reserved_bytes: number;
  trashed_bytes: number;
  quota_bytes: number;
  photo_count: number;
  updated_at: string;
}

export interface SessionProfile {
  user: UserRecord;
  settings: UserSettings;
  storage: StorageUsage;
}

export interface DeliveryURLs {
  thumbnail: string;
  preview: string;
  original: string;
  download: string;
  edited?: string;
}

export interface PhotoDTO {
  id: string;
  owner_id: string;
  cloudinary_asset_id: string;
  cloudinary_public_id: string;
  original_filename: string;
  mime_type: string;
  format: string;
  file_size_bytes: number;
  width: number;
  height: number;
  title: string;
  short_caption: string;
  detailed_description: string;
  primary_category: string;
  scene_description: string;
  quality_assessment: string;
  extracted_text: string;
  dominant_colors: string[];
  detected_objects: string[];
  exif_metadata: Record<string, unknown>;
  camera_make: string;
  camera_model: string;
  location_name: string;
  latitude?: number;
  longitude?: number;
  sha256_checksum: string;
  has_people: boolean;
  is_screenshot: boolean;
  is_document: boolean;
  processing_status: "pending" | "processing" | "completed" | "failed" | "skipped";
  analysis_version: number;
  edited_transformation: string;
  is_favorite: boolean;
  captured_at?: string;
  uploaded_at: string;
  deleted_at?: string;
  purge_after?: string;
  urls: DeliveryURLs;
}

export interface PhotoTagRow {
  id: string;
  name: string;
  source: string;
  confidence: number;
}

export interface AlbumDTO {
  id: string;
  owner_id: string;
  title: string;
  description: string;
  cover_photo_id?: string;
  cover_url?: string;
  is_smart: boolean;
  smart_status: "suggested" | "accepted" | "rejected";
  rule?: Record<string, unknown>;
  photo_count: number;
  created_at: string;
  updated_at: string;
}

export interface PhotoDetailDTO {
  photo: PhotoDTO;
  tags: PhotoTagRow[];
  albums: AlbumDTO[];
  ai_analysis?: Record<string, unknown>;
}

export interface SmartAlbumSuggestion {
  key: string;
  title: string;
  description: string;
  reason: string;
  photo_count: number;
  photo_ids: string[];
  cover_url?: string;
  rule: Record<string, unknown>;
}

export interface UploadSignatureResponse {
  reservation_id: string;
  photo_id: string;
  expires_at: string;
  upload: {
    upload_url: string;
    cloud_name: string;
    api_key: string;
    timestamp: string;
    signature: string;
    folder: string;
    public_id: string;
    type: string;
    context: string;
    notification_url?: string;
  };
}

export interface SearchHit {
  photo: PhotoDTO;
  score: number;
  vector_similarity?: number;
  matched_via: string[];
}

export interface SearchResponse {
  query: string;
  mode: "hybrid" | "fulltext" | "filter";
  total_count: number;
  results: SearchHit[];
}

export interface DuplicateGroup {
  group_key: string;
  match_type: "exact_sha256" | "perceptual_hash";
  estimated_savings_bytes: number;
  photos: PhotoDTO[];
}

export interface DuplicatesResponse {
  groups: DuplicateGroup[];
  estimated_savings_bytes: number;
}

export interface CategorySummary {
  id: string;
  slug: string;
  name: string;
  description: string;
  photo_count: number;
}

export interface PlaceSummary {
  location_name: string;
  photo_count: number;
  latest_at: string;
  cover_photo_id: string;
  cover_url: string;
}

export interface StorageUsageReport {
  usage: StorageUsage;
  used_percent: number;
  available_bytes: number;
  estimated_savings_bytes: number;
  largest_photos: Array<{
    id: string;
    original_filename: string;
    file_size_bytes: number;
    format: string;
    width: number;
    height: number;
    urls: DeliveryURLs;
  }>;
  category_breakdown: CategorySummary[];
}

export interface SharedLinkRecord {
  id: string;
  owner_id: string;
  album_id?: string | null;
  share_type: "public" | "private";
  title: string;
  recipient_email: string;
  allow_download: boolean;
  expires_at?: string | null;
  revoked_at?: string | null;
  access_count: number;
  photo_count: number;
  created_at: string;
}

export interface PublicShareView {
  id: string;
  title: string;
  share_type: "public" | "private";
  password_required: boolean;
  allow_download: boolean;
  expires_at?: string | null;
  photos: Array<{
    id: string;
    title: string;
    short_caption: string;
    original_filename: string;
    width: number;
    height: number;
    format: string;
    preview_url: string;
    thumbnail_url: string;
    download_url?: string;
  }>;
}

export interface NotificationRecord {
  id: string;
  user_id: string;
  type: string;
  title: string;
  message: string;
  read_at?: string | null;
  created_at: string;
}

export interface PersonDTO {
  id: string;
  owner_id: string;
  name: string;
  face_count: number;
  cover_url?: string;
  created_at: string;
}

export interface PeopleStatus {
  provider_configured: boolean;
  provider_name: string;
  face_grouping_consent: boolean;
  ready: boolean;
}

export interface EditOptions {
  crop?: { x: number; y: number; width: number; height: number };
  rotate?: number;
  flip_horizontal?: boolean;
  flip_vertical?: boolean;
  width?: number;
  height?: number;
  brightness?: number;
  contrast?: number;
  saturation?: number;
  grayscale?: boolean;
  blur?: number;
  sharpen?: number;
  filter?: string;
  enhance?: boolean;
  background_remove?: boolean;
}

export interface AIConversation {
  id: string;
  owner_id: string;
  title: string;
  created_at: string;
  updated_at: string;
}

export interface ToolTrace {
  name: string;
  args: Record<string, unknown>;
  result: Record<string, unknown>;
}

export interface PendingConfirmation {
  confirmation_id: string;
  action_type: string;
  summary: string;
}

export interface AIMessage {
  id: string;
  conversation_id: string;
  role: "user" | "assistant";
  content: string;
  tool_traces?: ToolTrace[];
  referenced_photos?: Array<{
    id: string;
    title: string;
    short_caption: string;
    primary_category: string;
    thumbnail_url: string;
    file_size_bytes: number;
  }>;
  referenced_albums?: Array<{
    id: string;
    title: string;
    photo_count: number;
    cover_url?: string;
  }>;
  pending_confirmation?: PendingConfirmation;
  created_at: string;
}

export interface AIChatResponse {
  conversation_id: string;
  reply: string;
  tool_traces: ToolTrace[];
  referenced_photos?: AIMessage["referenced_photos"];
  referenced_albums?: AIMessage["referenced_albums"];
  pending_confirmation?: PendingConfirmation;
}
