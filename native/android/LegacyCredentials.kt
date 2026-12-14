package dev.mygo

import android.content.Context
import android.util.Base64
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

internal object LegacyCredentials {
    private const val PREF_NAME = "account"
    private const val KEY_ALIAS = "opentj.credentials.v1"
    private val VALID_METHODS = setOf("LDAP3", "LDAP2", "LDAP", "default_method_localdb")

    fun load(context: Context): Map<String, Any> {
        val prefs = context.getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE)
        if (prefs.all.isEmpty()) {
            return mapOf("found" to false)
        }
        val username = prefs.getString("username", "").orEmpty()
        val rawMethod = prefs.getString("method", "LDAP3").orEmpty()
        val method = if (rawMethod in VALID_METHODS) rawMethod else "LDAP3"
        val remember = prefs.getBoolean("remember", false)
        if (!remember) {
            return mapOf(
                "found" to username.isNotBlank(),
                "username" to username,
                "method" to method,
                "remember" to false,
            )
        }
        return try {
            val encrypted = prefs.getString("password", null) ?: error("missing ciphertext")
            val iv = prefs.getString("iv", null) ?: error("missing iv")
            val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
            val key = (store.getKey(KEY_ALIAS, null) as? SecretKey) ?: error("missing keystore key")
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(
                Cipher.DECRYPT_MODE,
                key,
                GCMParameterSpec(128, Base64.decode(iv, Base64.NO_WRAP)),
            )
            cipher.updateAAD("${context.packageName}:credentials:v1".toByteArray(Charsets.UTF_8))
            val password = cipher.doFinal(Base64.decode(encrypted, Base64.NO_WRAP)).toString(Charsets.UTF_8)
            mapOf(
                "found" to true,
                "username" to username,
                "password" to password,
                "method" to method,
                "remember" to true,
            )
        } catch (error: Exception) {
            mapOf(
                "found" to username.isNotBlank(),
                "username" to username,
                "method" to method,
                "remember" to false,
                "decryptionError" to (error.message ?: "已保存的旧版密码无法读取，请重新输入"),
            )
        }
    }

    fun clear(context: Context) {
        val prefs = context.getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE)
        prefs.edit().clear().apply()
    }
}
