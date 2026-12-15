import java.io.PrintWriter;

import org.junit.platform.engine.DiscoverySelector;
import org.junit.platform.engine.discovery.DiscoverySelectors;
import org.junit.platform.engine.discovery.MethodSelector;
import org.junit.platform.launcher.core.LauncherDiscoveryRequestBuilder;
import org.junit.platform.launcher.core.LauncherFactory;
import org.junit.platform.launcher.listeners.SummaryGeneratingListener;

// Launched in source-file mode on the project's resolved test classpath.
// No project data is interpolated into this file.
class RunsJUnit {
    public static void main(String[] args) {
        try {
            Class<?> type = Class.forName(args[0], false, ClassLoader.getSystemClassLoader());
            DiscoverySelector selector = DiscoverySelectors.selectClass(type);
            if (args.length == 2) {
                // JUnit resolves the zero-argument method, including one
                // inherited from a superclass or interface.
                MethodSelector method = DiscoverySelectors.selectMethod(type, args[1]);
                try {
                    method.getJavaMethod();
                } catch (RuntimeException e) {
                    System.err.println("E_JUNIT_NO_MATCH  Check METHOD_NAME. The class has no zero-argument method with that name.");
                    System.exit(2);
                }
                selector = method;
            }
            var request = LauncherDiscoveryRequestBuilder.request().selectors(selector).build();
            var listener = new SummaryGeneratingListener();
            LauncherFactory.create().execute(request, listener);
            var summary = listener.getSummary();
            summary.printTo(new PrintWriter(System.out, true));
            if (summary.getTotalFailureCount() != 0) {
                summary.printFailuresTo(new PrintWriter(System.err, true));
                System.exit(1);
            }
            if (summary.getTestsFoundCount() == 0) {
                System.err.println("E_JUNIT_NO_MATCH  No tests found. Check the selector and test engine.");
                System.exit(2);
            }
        } catch (ReflectiveOperationException | LinkageError | RuntimeException e) {
            System.err.println("E_JUNIT_RUNTIME  Check the selected test, JUnit Platform launcher and engine on testRuntimeClasspath.");
            e.printStackTrace(System.err);
            System.exit(5);
        }
    }
}
