export const MAX_UPLOAD_BYTES = 10 * 1024 * 1024

/** Returns an error message if the file should not be uploaded, otherwise null. */
export function validateFile(file: File): string | null {
  if (!/\.(pdf|docx)$/i.test(file.name)) return 'Only PDF and DOCX files are supported.'
  if (file.size === 0) return 'The file is empty.'
  if (file.size > MAX_UPLOAD_BYTES) return 'The file is larger than 10 MB.'
  return null
}
