package id.gonvr.cctv.core

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class Me(val name: String, val email: String)

@Serializable
data class Workspace(val id: Long, val slug: String, val name: String, val timezone: String)

@Serializable
data class Camera(
    val id: Long,
    val code: String,
    val name: String,
    @SerialName("is_active") val isActive: Boolean = true,
    @SerialName("can_download") val canDownload: Boolean = false,
    val recording: Boolean = false,
    @SerialName("main_codec") val mainCodec: String = "",
    @SerialName("sub_codec") val subCodec: String = "",
)

/** Kamera beserta gedungnya, seperti yang dipakai semua layar. */
data class Site(val workspace: Workspace, val camera: Camera) {
    val title: String get() = "${workspace.name} - ${camera.name}"
}

/** Kelompok: daftar kamera dari gedung mana saja, dibuat di web. */
@Serializable
data class Group(val id: Long, val name: String, @SerialName("camera_ids") val cameraIds: List<Long>)

@Serializable
data class Recording(
    val id: Long,
    @SerialName("started_at") val startedAt: String,
    @SerialName("duration_ms") val durationMs: Long,
    @SerialName("time_uncertain") val timeUncertain: Boolean = false,
    @SerialName("file_size") val fileSize: Long = 0,
)

@Serializable
data class Pairing(
    @SerialName("device_code") val deviceCode: String,
    @SerialName("user_code") val userCode: String,
    @SerialName("expires_in") val expiresIn: Int,
    val interval: Int = 5,
)
