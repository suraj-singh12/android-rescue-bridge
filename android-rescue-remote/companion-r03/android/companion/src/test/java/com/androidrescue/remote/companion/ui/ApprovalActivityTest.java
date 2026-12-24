package com.androidrescue.remote.companion.ui;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;
import static org.robolectric.Shadows.shadowOf;

import android.os.Looper;
import android.util.TypedValue;
import android.widget.Button;
import android.widget.CheckBox;
import android.widget.TextView;

import com.androidrescue.remote.companion.R;
import com.androidrescue.remote.companion.core.Core;
import com.androidrescue.remote.companion.core.FakeCore;
import com.androidrescue.remote.companion.session.ServiceTestSupport;
import com.androidrescue.remote.companion.session.SessionModel;

import org.junit.After;
import org.junit.Before;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.robolectric.Robolectric;
import org.robolectric.RobolectricTestRunner;

@RunWith(RobolectricTestRunner.class)
public class ApprovalActivityTest {
    private FakeCore core;

    @Before
    public void setUp() {
        core = new FakeCore();
        Core.setForTesting(core);
        SessionModel.get().resetForTesting();
        ServiceTestSupport.startService();
        core.listener.onApprovalRequest(7, "Alice's laptop", "87E7-1B18-CD99", "557 059");
        shadowOf(Looper.getMainLooper()).idle();
    }

    @After
    public void tearDown() {
        Core.setForTesting(null);
    }

    @Test
    public void allowOnlyAfterConfirmation() {
        ApprovalActivity a = Robolectric.buildActivity(ApprovalActivity.class).setup().get();
        assertEquals("Alice's laptop", ((TextView) a.findViewById(R.id.desktop_name)).getText().toString());
        assertEquals("87E7-1B18-CD99", ((TextView) a.findViewById(R.id.desktop_key)).getText().toString());
        TextView sas = a.findViewById(R.id.sas);
        assertEquals("557 059", sas.getText().toString());
        float minPx = TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_SP, 40, a.getResources().getDisplayMetrics());
        assertTrue("code is shown in very large type", sas.getTextSize() >= minPx);

        Button allow = a.findViewById(R.id.allow);
        Button deny = a.findViewById(R.id.deny);
        CheckBox confirm = a.findViewById(R.id.confirm);
        // R0.4 SR-11: taps through another app's overlay are ignored.
        assertTrue(allow.getFilterTouchesWhenObscured());
        assertTrue(confirm.getFilterTouchesWhenObscured());
        assertFalse(allow.isEnabled());
        assertTrue(deny.isEnabled());

        // Even a forced click without the tick must not approve.
        allow.performClick();
        assertTrue(core.session.approved.isEmpty());
        assertFalse(a.isFinishing());

        confirm.performClick();
        assertTrue(allow.isEnabled());
        confirm.performClick();
        assertFalse("un-ticking disables Allow again", allow.isEnabled());
        confirm.performClick();

        allow.performClick();
        assertEquals(1, core.session.approved.size());
        assertEquals(7L, (long) core.session.approved.get(0));
        assertTrue(core.session.denied.isEmpty());
        assertTrue(a.isFinishing());
    }

    @Test
    public void denyIsAlwaysAvailable() {
        ApprovalActivity a = Robolectric.buildActivity(ApprovalActivity.class).setup().get();
        ((Button) a.findViewById(R.id.deny)).performClick();
        assertEquals(1, core.session.denied.size());
        assertEquals(7L, (long) core.session.denied.get(0));
        assertTrue(core.session.approved.isEmpty());
        assertTrue(a.isFinishing());
    }

    @Test
    public void dismissedWhenCoreTimesOut() {
        ApprovalActivity a = Robolectric.buildActivity(ApprovalActivity.class).setup().get();
        assertFalse(a.isFinishing());
        // The core reports an unanswered request with approval_closed.
        core.listener.onEvent("{\"type\":\"approval_closed\",\"request_id\":7,\"reason\":\"timeout\"}");
        shadowOf(Looper.getMainLooper()).idle();
        assertTrue(a.isFinishing());
        assertTrue(core.session.approved.isEmpty());
    }

    /** R0.4 SR-02: an unrelated connection ending ("waiting") must not remove the prompt. */
    @Test
    public void staysOpenWhenAnotherConnectionReturnsToWaiting() {
        ApprovalActivity a = Robolectric.buildActivity(ApprovalActivity.class).setup().get();
        core.listener.onEvent("{\"type\":\"state\",\"state\":\"waiting\",\"path\":\"p2p\",\"reason\":\"\"}");
        core.listener.onEvent("{\"type\":\"state\",\"state\":\"transferring\",\"path\":\"relay\",\"reason\":\"\"}");
        shadowOf(Looper.getMainLooper()).idle();
        assertFalse(a.isFinishing());
        CheckBox confirm = a.findViewById(R.id.confirm);
        confirm.setChecked(true);
        ((Button) a.findViewById(R.id.allow)).performClick();
        assertEquals(1, core.session.approved.size());
        assertEquals(7L, (long) core.session.approved.get(0));
    }

    @Test
    public void dismissedWhenSessionEnds() {
        ApprovalActivity a = Robolectric.buildActivity(ApprovalActivity.class).setup().get();
        core.listener.onEvent("{\"type\":\"state\",\"state\":\"ended\",\"path\":\"\",\"reason\":\"revoked\"}");
        shadowOf(Looper.getMainLooper()).idle();
        assertTrue(a.isFinishing());
    }

    @Test
    public void finishesImmediatelyWithoutPendingRequest() {
        core.listener.onEvent("{\"type\":\"state\",\"state\":\"connected\",\"path\":\"\",\"reason\":\"\"}");
        shadowOf(Looper.getMainLooper()).idle();
        ApprovalActivity a = Robolectric.buildActivity(ApprovalActivity.class).setup().get();
        assertTrue(a.isFinishing());
    }
}
