package com.abrar.voyahiran.feature.remote.install

internal enum class TBoxInstallStage(val label:String) {
    CONNECTING("در حال اتصال به تی‌باکس"),
    PREPARING("در حال آماده‌سازی فایل‌های نصب"),
    TRANSFERRING("در حال انتقال فایل‌ها"),
    VERIFYING("در حال بررسی فایل‌های نصب"),
    PREPARING_DEVICE("در حال آماده‌سازی تی‌باکس"),
    INSTALLING("در حال نصب برنامه"),
    STARTING("در حال راه‌اندازی سرویس‌ها"),
    RADIO("در حال آماده‌سازی ارتباط موبایل"),
    POST_REBOOT("در حال تکمیل تنظیمات تی‌باکس"),
    REBOOTING("منتظر راه‌اندازی دوبارهٔ تی‌باکس"),
    CHECKING("در حال بررسی نهایی نصب");

    companion object {
        fun checkpoint(code:String):TBoxInstallStage = when(code) {
            "I110" -> PREPARING_DEVICE
            "I111" -> INSTALLING
            "I120" -> INSTALLING
            "I130" -> STARTING
            "I140" -> RADIO
            "I199" -> CHECKING
            else -> VERIFYING
        }
    }
}
