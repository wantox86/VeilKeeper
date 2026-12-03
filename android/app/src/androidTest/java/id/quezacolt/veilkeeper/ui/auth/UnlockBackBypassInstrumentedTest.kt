package id.quezacolt.veilkeeper.ui.auth

import android.content.Intent
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.createEmptyComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.test.core.app.ActivityScenario
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import id.quezacolt.veilkeeper.MainActivity
import id.quezacolt.veilkeeper.data.AuthSessionHolder
import id.quezacolt.veilkeeper.data.VaultLockState
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

/**
 * Reproduces the back-button lock bypass bug:
 * 1. User is unlocked on Home (back stack = [HOME]).
 * 2. Auto-lock / screen-off locks the vault -> UnlockScreen is pushed on top ([HOME, UNLOCK]).
 * 3. User presses the system Back button on UnlockScreen.
 *
 * Expected: BackHandler moves the task to background (or stays locked on UnlockScreen)
 * and NEVER pops UnlockScreen to reveal Home while VaultLockState.LOCKED.
 */
@RunWith(AndroidJUnit4::class)
class UnlockBackBypassInstrumentedTest {

    @get:Rule
    val composeRule = createEmptyComposeRule()

    @Before
    fun setUp() {
        AuthSessionHolder.clear()
    }

    @After
    fun tearDown() {
        AuthSessionHolder.clear()
    }

    @Test
    fun pressingBackOnUnlockScreenDoesNotRevealLockedHome() {
        // 1. Start unlocked so MainActivity launches on ROUTE_HOME
        AuthSessionHolder.set(
            sessionToken = "qa-dummy-session-token",
            vaultDataKey = ByteArray(32) { 0x42 },
            email = "qa@example.com",
        )

        ActivityScenario.launch(MainActivity::class.java).use { scenario ->
            composeRule.waitForIdle()

            // 2. Simulate screen-off / auto-lock while on Home -> pushes ROUTE_UNLOCK on top of ROUTE_HOME
            AuthSessionHolder.lock()
            composeRule.waitUntil(timeoutMillis = 5_000) {
                runCatching {
                    composeRule.onNodeWithText("Vault locked").assertIsDisplayed()
                    true
                }.getOrDefault(false)
            }

            // 3. Simulate pressing system Back button on UnlockScreen
            // BackHandler moves the task to background instead of popping UnlockScreen off the NavHost.
            scenario.onActivity { activity ->
                activity.onBackPressedDispatcher.onBackPressed()
            }

            // 4. Bring the app back to foreground (like reopening from launcher/recents)
            val context = ApplicationProvider.getApplicationContext<android.content.Context>()
            val relaunch = Intent(context, MainActivity::class.java).apply {
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_REORDER_TO_FRONT)
            }
            context.startActivity(relaunch)

            // 5. Vault must still be LOCKED and UnlockScreen must still be the active screen (NEVER Home)
            assertEquals(VaultLockState.LOCKED, AuthSessionHolder.lockState.value)
            composeRule.waitUntil(timeoutMillis = 5_000) {
                runCatching {
                    composeRule.onNodeWithText("Vault locked").assertIsDisplayed()
                    true
                }.getOrDefault(false)
            }
        }
    }
}
