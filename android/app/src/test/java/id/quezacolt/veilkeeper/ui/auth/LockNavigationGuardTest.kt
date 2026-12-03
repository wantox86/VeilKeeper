package id.quezacolt.veilkeeper.ui.auth

import id.quezacolt.veilkeeper.data.VaultLockState
import org.junit.Assert.assertEquals
import org.junit.Test

class LockNavigationGuardTest {

    @Test
    fun `locked state on home redirects back to unlock`() {
        assertEquals(
            LockNavAction.NAVIGATE_UNLOCK,
            decideLockNavigation(VaultLockState.LOCKED, ROUTE_HOME),
        )
    }

    @Test
    fun `locked state on deep vault screens redirects back to unlock`() {
        for (route in listOf("category/{categoryId}", "item/{itemId}", "add-item/{categoryId}", ROUTE_SETTINGS, ROUTE_DEVICES)) {
            assertEquals(
                "Expected redirect to unlock for $route",
                LockNavAction.NAVIGATE_UNLOCK,
                decideLockNavigation(VaultLockState.LOCKED, route),
            )
        }
    }

    @Test
    fun `locked state already on unlock does nothing`() {
        assertEquals(
            LockNavAction.NONE,
            decideLockNavigation(VaultLockState.LOCKED, ROUTE_UNLOCK),
        )
    }

    @Test
    fun `unlocked state on unlock pops or navigates home`() {
        assertEquals(
            LockNavAction.POP_OR_NAVIGATE_HOME,
            decideLockNavigation(VaultLockState.UNLOCKED, ROUTE_UNLOCK),
        )
    }

    @Test
    fun `unlocked state on home does nothing`() {
        assertEquals(
            LockNavAction.NONE,
            decideLockNavigation(VaultLockState.UNLOCKED, ROUTE_HOME),
        )
    }

    @Test
    fun `logged out state on protected route redirects to login`() {
        assertEquals(
            LockNavAction.NAVIGATE_LOGIN,
            decideLockNavigation(VaultLockState.LOGGED_OUT, ROUTE_HOME),
        )
        assertEquals(
            LockNavAction.NAVIGATE_LOGIN,
            decideLockNavigation(VaultLockState.LOGGED_OUT, ROUTE_UNLOCK),
        )
    }

    @Test
    fun `logged out state on login or register does nothing`() {
        assertEquals(
            LockNavAction.NONE,
            decideLockNavigation(VaultLockState.LOGGED_OUT, ROUTE_LOGIN),
        )
        assertEquals(
            LockNavAction.NONE,
            decideLockNavigation(VaultLockState.LOGGED_OUT, ROUTE_REGISTER),
        )
    }
}
