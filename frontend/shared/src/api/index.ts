export { ApiError, SESSION_LOST } from './client'

export { me, login, register, logout } from './auth'
export type { User, Credentials, AuthResult } from './auth'

export { changePassword, deactivate } from './settings'

export { listFiles, uploadFile, deleteFile, downloadUrl } from './files'
export type { FileRecord, UploadResult } from './files'

export {
  listRemotes,
  getPairingKey,
  addRemote,
  deactivateRemote,
  deleteRemote,
  setupScript,
} from './remotes'
export type { Remote, NewRemote } from './remotes'
