package demo;

import java.lang.management.ManagementFactory;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;

@SpringBootApplication
public class Boot {
    public static void main(String[] args) {
        try (var context = SpringApplication.run(Boot.class, args)) {
            var env = context.getEnvironment();
            System.out.println("profiles=" + String.join(",", env.getActiveProfiles()));
            System.out.println("resource=" + env.getProperty("demo.resource"));
            System.out.println("value=" + env.getProperty("demo.value"));
            System.out.println("cli=" + env.getProperty("demo.cli"));
            System.out.println("jmx=" + env.getProperty("spring.jmx.enabled", "false"));
            System.out.println("optimized=" + ManagementFactory.getRuntimeMXBean()
                .getInputArguments().contains("-XX:TieredStopAtLevel=1"));
        }
    }
}
