import { ApiError } from "@/lib/api-client"
import { MediaUploadError } from "@/features/media/upload"

const GENERIC_ERROR = "Something went wrong. Please try again."

export function mediaErrorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    switch (error.status) {
      case 400:
        return error.message
      case 403:
        return "You do not have permission to manage media in this organization."
      case 404:
        return "This media is no longer available."
      case 409:
        return "The upload is not ready yet. Try again."
      case 502:
        return "Media storage is unavailable. Try again."
      default:
        return GENERIC_ERROR
    }
  }

  if (error instanceof MediaUploadError) {
    if (error.status === 403) {
      return "Storage rejected the upload. Check the B2 CORS and signed headers."
    }
    if (error.status === 0) {
      return "Upload failed. Check your connection and try again."
    }
    return "Upload failed. Check the file and try again."
  }

  if (error instanceof TypeError) {
    return "Could not reach the server. Check your connection and try again."
  }

  return GENERIC_ERROR
}
