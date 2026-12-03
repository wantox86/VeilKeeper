package id.quezacolt.veilkeeper.ui.auth

import id.quezacolt.veilkeeper.data.VaultLockState

const val ROUTE_LOGIN = "login"
const val ROUTE_REGISTER = "register"
const val ROUTE_UNLOCK = "unlock"
const val ROUTE_HOME = "home"
const val ROUTE_SETTINGS = "settings"
const val ROUTE_DEVICES = "devices"

enum class LockNavAction {
    NONE,
    NAVIGATE_UNLOCK,
    POP_OR_NAVIGATE_HOME,
    NAVIGATE_LOGIN,
}

/**
 * Pure navigation-guard decision for global [VaultLockState] enforcement.
 *
 * Evaluated whenever EITHER [lockState] OR [currentRoute] changes so that
 * even if the user somehow leaves [ROUTE_UNLOCK] while still [VaultLockState.LOCKED]
 * (e.g. via back navigation, process restoration, or a race), the app
 * immediately redirects back to [ROUTE_UNLOCK] instead of exposing a locked
 * vault screen underneath.
 */
fun decideLockNavigation(lockState: VaultLockState, currentRoute: String?): LockNavAction {
    return when (lockState) {
        VaultLockState.LOCKED ->
            if (currentRoute != ROUTE_UNLOCK) LockNavAction.NAVIGATE_UNLOCK else LockNavAction.NONE
        VaultLockState.UNLOCKED ->
            if (currentRoute == ROUTE_UNLOCK) LockNavAction.POP_OR_NAVIGATE_HOME else LockNavAction.NONE
        VaultLockState.LOGGED_OUT ->
            if (currentRoute != ROUTE_LOGIN && currentRoute != ROUTE_REGISTER) {
                LockNavAction.NAVIGATE_LOGIN
            } else {
                LockNavAction.NONE
            }
    }
}
