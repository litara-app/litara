package com.litara.app

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.litara.feature.litara.LitaraShell
import com.litara.feature.litara.LitaraSignInRoute
import com.litara.ui.LocalImageUrls
import com.litara.ui.theme.LitaraStatusBar

/** Root composable: the app for a signed-in account, otherwise sign-in. */
@Composable
fun LitaraApp() {
    val rootVm: RootViewModel = hiltViewModel()
    val signedIn by rootVm.signedIn.collectAsStateWithLifecycle()
    CompositionLocalProvider(LocalImageUrls provides rootVm.imageUrls) {
        if (signedIn) {
            LitaraShell()
        } else {
            Box(Modifier.fillMaxSize()) {
                Surface { LitaraSignInRoute() }
                LitaraStatusBar()
            }
        }
    }
}
