package com.androidrescue.remote.companion.ui;

import android.app.Activity;
import android.content.Context;
import android.graphics.Insets;
import android.util.AttributeSet;
import android.view.WindowInsets;
import android.widget.LinearLayout;
import com.androidrescue.remote.companion.R;

/** A centered reading measure, with system and IME insets outside the column. */
public final class ReadingColumn extends LinearLayout {
    public ReadingColumn(Context context, AttributeSet attrs) {
        super(context, attrs);
    }

    @Override protected void onMeasure(int width, int height) {
        int max = Math.round(560 * getResources().getDisplayMetrics().density);
        super.onMeasure(MeasureSpec.makeMeasureSpec(Math.min(MeasureSpec.getSize(width), max),
                MeasureSpec.EXACTLY), height);
    }

    static void install(Activity activity) {
        activity.getWindow().setDecorFitsSystemWindows(false);
        activity.findViewById(R.id.root).setOnApplyWindowInsetsListener((v, insets) -> {
            Insets i = insets.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.ime()
                    | WindowInsets.Type.displayCutout());
            v.setPadding(i.left, i.top, i.right, i.bottom);
            return WindowInsets.CONSUMED;
        });
    }
}
