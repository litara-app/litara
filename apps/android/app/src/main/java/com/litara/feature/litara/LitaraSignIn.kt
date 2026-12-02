package com.litara.feature.litara

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Login
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.ExpandLess
import androidx.compose.material.icons.outlined.ExpandMore
import androidx.compose.material.icons.outlined.Tune
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.litara.R
import com.litara.core.network.UserCaSettings

/** Test tags used by the instrumentation flows. */
object LitaraTags {
    const val URL = "litara-url"
    const val OPTIONS = "litara-connection-options"
    const val INSECURE = "litara-insecure"
    const val USER = "litara-user"
    const val PASSWORD = "litara-password"
    const val SIGN_IN = "litara-sign-in"
    const val TRUST_USER_CAS = "litara-trust-user-cas"
    const val FINISHED = "litara-finished"
    const val ERROR = "litara-error"
    fun chapter(label: String) = "litara-chapter-$label"
}

// The theme a person chose for Litara is not known before sign-in, so this screen is deliberately
// neutral: plain greys and the blue of the logo, in the light or dark mode the app is showing.
private val NeutralLight = lightColorScheme(
    primary = Color(0xFF1864AB),
    onPrimary = Color.White,
    background = Color(0xFFF7F7F8),
    onBackground = Color(0xFF17181C),
    surface = Color.White,
    onSurface = Color(0xFF17181C),
    onSurfaceVariant = Color(0xFF565A63),
    outline = Color(0xFF858A93),
    error = Color(0xFF8F1D1D),
    errorContainer = Color(0xFFFDEAEA),
    onErrorContainer = Color(0xFF8F1D1D),
)

private val NeutralDark = darkColorScheme(
    primary = Color(0xFF4DABF7),
    onPrimary = Color(0xFF04121F),
    background = Color(0xFF121316),
    onBackground = Color(0xFFECECF0),
    surface = Color(0xFF1B1D22),
    onSurface = Color(0xFFECECF0),
    onSurfaceVariant = Color(0xFFB4B8C1),
    outline = Color(0xFF7B808A),
    error = Color(0xFFFFA8A8),
    errorContainer = Color(0xFF3A1717),
    onErrorContainer = Color(0xFFFFC9C9),
)

/** Signing in to a Litara server; success replaces this screen with the app. */
@Composable
fun LitaraSignInRoute(vm: LitaraSignInViewModel = hiltViewModel()) {
    val ui by vm.ui.collectAsStateWithLifecycle()
    // Follows the surrounding app theme rather than the system, so the status bar icons stay readable.
    val dark = MaterialTheme.colorScheme.background.luminance() < 0.5f
    MaterialTheme(colorScheme = if (dark) NeutralDark else NeutralLight, typography = MaterialTheme.typography) {
        Surface(color = MaterialTheme.colorScheme.background, contentColor = MaterialTheme.colorScheme.onBackground) {
            BoxWithConstraints(Modifier.fillMaxSize().safeDrawingPadding(), contentAlignment = Alignment.TopCenter) {
                // At least as tall as the screen, so the connection options sit at the bottom until space runs out.
                val screen = maxHeight
                Column(
                    Modifier.widthIn(max = 480.dp).fillMaxWidth().verticalScroll(rememberScrollState())
                        .heightIn(min = screen).padding(horizontal = 28.dp),
                ) {
                    Brand()
                    SignIn(vm, ui)
                }
            }
        }
    }
}

@Composable
private fun Brand() {
    Column(
        Modifier.fillMaxWidth().padding(top = 48.dp, bottom = 32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        // Decorative: the name directly below says the same thing.
        Image(painterResource(R.drawable.ic_litara_logo), contentDescription = null, modifier = Modifier.size(76.dp))
        Text(stringResource(R.string.app_name), fontSize = 32.sp, fontWeight = FontWeight.Bold,
            modifier = Modifier.semantics { heading() })
        Text(stringResource(R.string.litara_subtitle), fontSize = 15.sp, color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center)
    }
}

@Composable
private fun ColumnScope.SignIn(vm: LitaraSignInViewModel, ui: SignInUi) {
    var url by rememberSaveable { mutableStateOf("") }
    var insecure by rememberSaveable { mutableStateOf(false) }
    var user by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    var showPassword by rememberSaveable { mutableStateOf(false) }
    val certificateHost = UserCaSettings.httpsHost(url)
    // Consent is per host, so the switch returns to the saved choice whenever the host changes.
    var trustUserCas by rememberSaveable(certificateHost) { mutableStateOf(vm.trustsUserCas(url)) }
    // Until the person opens or closes them, the options show themselves when they matter: an unencrypted
    // address needs its opt-in, and a setting that weakens the connection should not be on out of sight.
    var optionsChoice by rememberSaveable { mutableStateOf<Boolean?>(null) }
    val optionsOpen = optionsChoice ?: (url.trim().startsWith("http://", ignoreCase = true) || insecure || trustUserCas)
    val submit = { if (!ui.busy) vm.signIn(url, insecure, user, password, trustUserCas) }

    Column(verticalArrangement = Arrangement.spacedBy(16.dp)) {
        ui.error?.let { ErrorMessage(it, vm::clearError) }
        Field(
            url, { url = it }, stringResource(R.string.litara_url_label), Modifier.testTag(LitaraTags.URL),
            placeholder = stringResource(R.string.litara_url_example),
            keyboard = KeyboardOptions(keyboardType = KeyboardType.Uri, capitalization = KeyboardCapitalization.None,
                autoCorrectEnabled = false, imeAction = ImeAction.Next),
        )
        Field(
            user, { user = it }, stringResource(R.string.litara_username), Modifier.testTag(LitaraTags.USER),
            // The email kind, although a username need not be an address: for plain text some keyboards still
            // rewrite the word on leaving the field, autocorrect off or not (hyphens became spaces).
            keyboard = KeyboardOptions(keyboardType = KeyboardType.Email, capitalization = KeyboardCapitalization.None,
                autoCorrectEnabled = false, imeAction = ImeAction.Next),
        )
        Field(
            password, { password = it }, stringResource(R.string.litara_password), Modifier.testTag(LitaraTags.PASSWORD),
            keyboard = KeyboardOptions(keyboardType = KeyboardType.Password, autoCorrectEnabled = false,
                imeAction = ImeAction.Done),
            actions = KeyboardActions(onDone = { submit() }),
            transformation = if (showPassword) VisualTransformation.None else PasswordVisualTransformation(),
        ) {
            IconButton({ showPassword = !showPassword }) {
                Icon(
                    if (showPassword) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility,
                    stringResource(if (showPassword) R.string.litara_hide_password else R.string.litara_show_password),
                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        Button(submit, Modifier.fillMaxWidth().heightIn(min = 52.dp).testTag(LitaraTags.SIGN_IN), enabled = !ui.busy) {
            if (ui.busy) {
                CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
            } else {
                Icon(Icons.AutoMirrored.Filled.Login, contentDescription = null, modifier = Modifier.size(20.dp))
            }
            Text(stringResource(if (ui.busy) R.string.litara_signing_in else R.string.litara_sign_in),
                fontSize = 16.sp, modifier = Modifier.padding(start = 10.dp))
        }
    }

    Spacer(Modifier.weight(1f).heightIn(min = 16.dp))

    TextButton(
        { optionsChoice = !optionsOpen },
        Modifier.align(Alignment.CenterHorizontally).heightIn(min = 48.dp).testTag(LitaraTags.OPTIONS),
    ) {
        Icon(Icons.Outlined.Tune, contentDescription = null, modifier = Modifier.size(18.dp),
            tint = MaterialTheme.colorScheme.onSurfaceVariant)
        Text(stringResource(R.string.litara_connection_options), color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = 8.dp))
        Icon(
            if (optionsOpen) Icons.Outlined.ExpandLess else Icons.Outlined.ExpandMore,
            stringResource(if (optionsOpen) R.string.litara_options_shown else R.string.litara_options_hidden),
            modifier = Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
    if (optionsOpen) {
        // The whole row is the checkbox's touch target, so tapping the words works too.
        Row(
            Modifier.fillMaxWidth().toggleable(insecure, role = Role.Checkbox, onValueChange = { insecure = it }).testTag(LitaraTags.INSECURE),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Checkbox(insecure, onCheckedChange = null)
            Setting(stringResource(R.string.litara_insecure), stringResource(R.string.litara_insecure_desc), Modifier.weight(1f))
        }
        if (certificateHost != null) {
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
                Setting(stringResource(R.string.settings_trust_user_cas),
                    stringResource(R.string.settings_trust_user_cas_desc, certificateHost), Modifier.weight(1f))
                Switch(trustUserCas, { trustUserCas = it }, Modifier.testTag(LitaraTags.TRUST_USER_CAS))
            }
        }
    }
    Spacer(Modifier.height(16.dp))
}

@Composable
private fun Setting(title: String, detail: String, modifier: Modifier) {
    Column(modifier.padding(vertical = 8.dp)) {
        Text(title)
        Text(detail, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun ErrorMessage(message: String, dismiss: () -> Unit) {
    Row(
        Modifier.fillMaxWidth()
            .background(MaterialTheme.colorScheme.errorContainer, RoundedCornerShape(12.dp))
            .clickable(onClickLabel = stringResource(R.string.litara_dismiss), onClick = dismiss)
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .semantics { liveRegion = LiveRegionMode.Polite },
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(Icons.Outlined.ErrorOutline, contentDescription = null, tint = MaterialTheme.colorScheme.onErrorContainer)
        Text(message, color = MaterialTheme.colorScheme.onErrorContainer, fontSize = 14.sp,
            modifier = Modifier.testTag(LitaraTags.ERROR))
    }
}

/**
 * A text field with its name above it. The name is drawn inside the field's decoration, which makes it part of
 * the field for screen readers and lets a tap on it focus the field.
 */
@Composable
private fun Field(
    value: String,
    onValueChange: (String) -> Unit,
    label: String,
    modifier: Modifier,
    keyboard: KeyboardOptions,
    placeholder: String = "",
    actions: KeyboardActions = KeyboardActions.Default,
    transformation: VisualTransformation = VisualTransformation.None,
    trailing: (@Composable () -> Unit)? = null,
) {
    var focused by remember { mutableStateOf(false) }
    val colors = MaterialTheme.colorScheme
    BasicTextField(
        value = value,
        onValueChange = onValueChange,
        modifier = modifier.fillMaxWidth().onFocusChanged { focused = it.isFocused },
        singleLine = true,
        textStyle = TextStyle(color = colors.onSurface, fontSize = 16.sp),
        keyboardOptions = keyboard,
        keyboardActions = actions,
        visualTransformation = transformation,
        cursorBrush = SolidColor(colors.primary),
        decorationBox = { input ->
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(label, fontSize = 13.sp, fontWeight = FontWeight.Medium, color = colors.onSurfaceVariant)
                Surface(
                    color = colors.surface,
                    shape = RoundedCornerShape(12.dp),
                    border = BorderStroke(if (focused) 2.dp else 1.dp, if (focused) colors.primary else colors.outline),
                ) {
                    Row(Modifier.fillMaxWidth().heightIn(min = 52.dp), verticalAlignment = Alignment.CenterVertically) {
                        Box(Modifier.weight(1f).padding(horizontal = 16.dp)) {
                            if (value.isEmpty()) Text(placeholder, fontSize = 16.sp, color = colors.onSurfaceVariant)
                            input()
                        }
                        trailing?.invoke()
                    }
                }
            }
        },
    )
}
